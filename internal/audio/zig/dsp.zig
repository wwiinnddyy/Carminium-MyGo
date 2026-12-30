const std = @import("std");

/// A small, deterministic native effects chain.  State is allocated for each
/// playback stream (there is deliberately no process-wide current/next state).
/// The chain is intentionally conservative: it uses bounded first-order
/// filters and a soft-knee compressor rather than pretending to be the UVR
/// model used by the browser build.  Vocal control is therefore truthful
/// center extraction only; a native model backend is not available here.
pub const State = struct {
    allocator: std.mem.Allocator,
    sample_rate: u32,
    channels: u16,
    config_version: u64 = 0,

    eq_enabled: bool = false,
    eq_bands: [EQ_BANDS]f32 = [_]f32{0.0} ** EQ_BANDS,
    dynamic_bass: bool = false,
    vocal_enhance: bool = false,
    vocal_control: bool = false,
    vocal_volume: f32 = 1.0,
    compressor_enabled: bool = false,
    hearing_protection: bool = false,
    spatial_audio: bool = true,
    spatial_width: f32 = 1.2,
    spatial_depth: f32 = 0.45,
    spatial_intensity: f32 = 0.5,
    spatial_externalization: f32 = 0.45,
    spatial_room: f32 = 0.4,
    spatial_reflections: f32 = 0.62,
    spatial_tail: f32 = 0.6,

    // Per-channel history.  These slices are sized at create time so two
    // simultaneous streams cannot share filter or compressor envelopes.
    prev_samples: []f32,
    eq_state: []f32,
    bass_state: []f32,
    vocal_bass_lp: f32 = 0.0,
    compressor_envelope: []f32,
    spatial_reflection: []f32,

    const EQ_BANDS = 16;
    const EQ_FREQS = [_]f32{
        31.0, 62.0, 125.0, 250.0, 500.0, 1000.0, 2000.0, 4000.0,
        8000.0, 12000.0, 16000.0, 20000.0, 24000.0, 28000.0, 32000.0, 38000.0,
    };

    pub fn create(allocator: std.mem.Allocator, sample_rate: u32, channels: u16) !*State {
        const ch: usize = if (channels == 0) 2 else @as(usize, channels);
        const state = try allocator.create(State);
        errdefer allocator.destroy(state);
        state.* = .{
            .allocator = allocator,
            .sample_rate = if (sample_rate == 0) 48000 else sample_rate,
            .channels = @intCast(ch),
            .prev_samples = undefined,
            .eq_state = undefined,
            .bass_state = undefined,
            .compressor_envelope = undefined,
            .spatial_reflection = undefined,
        };
        state.prev_samples = try allocator.alloc(f32, ch);
        errdefer allocator.free(state.prev_samples);
        state.eq_state = try allocator.alloc(f32, ch * EQ_BANDS);
        errdefer allocator.free(state.eq_state);
        state.bass_state = try allocator.alloc(f32, ch);
        errdefer allocator.free(state.bass_state);
        state.compressor_envelope = try allocator.alloc(f32, ch);
        errdefer allocator.free(state.compressor_envelope);
        state.spatial_reflection = try allocator.alloc(f32, ch);
        @memset(state.prev_samples, 0.0);
        @memset(state.eq_state, 0.0);
        @memset(state.bass_state, 0.0);
        @memset(state.compressor_envelope, 0.0);
        @memset(state.spatial_reflection, 0.0);
        return state;
    }

    pub fn deinit(self: *State) void {
        self.allocator.free(self.prev_samples);
        self.allocator.free(self.eq_state);
        self.allocator.free(self.bass_state);
        self.allocator.free(self.compressor_envelope);
        self.allocator.free(self.spatial_reflection);
        self.allocator.destroy(self);
    }

    fn clampf(value: f32, low: f32, high: f32) f32 {
        if (!std.math.isFinite(value)) return low;
        return if (value < low) low else if (value > high) high else value;
    }

    fn skipSpace(text: []const u8, at: usize) usize {
        var i = at;
        while (i < text.len and (text[i] == ' ' or text[i] == '\n' or text[i] == '\r' or text[i] == '\t')) : (i += 1) {}
        return i;
    }

    // Return the byte after a named JSON key's colon.  This intentionally
    // accepts only the flat settings object; malformed JSON simply leaves the
    // previous value in place instead of trapping or resetting the chain.
    fn valueStart(config: []const u8, key: []const u8) ?usize {
        const key_pos = std.mem.indexOf(u8, config, key) orelse return null;
        var i = key_pos + key.len;
        while (i < config.len and config[i] != ':') : (i += 1) {}
        if (i == config.len) return null;
        i += 1;
        i = skipSpace(config, i);
        return if (i < config.len) i else null;
    }

    fn number(config: []const u8, key: []const u8) ?f32 {
        const start = valueStart(config, key) orelse return null;
        var end = start;
        while (end < config.len and config[end] != ',' and config[end] != '}' and config[end] != ']') : (end += 1) {}
        while (end > start and (config[end - 1] == ' ' or config[end - 1] == '\n' or config[end - 1] == '\r' or config[end - 1] == '\t')) : (end -= 1) {}
        if (end <= start) return null;
        const parsed = std.fmt.parseFloat(f32, config[start..end]) catch return null;
        return if (std.math.isFinite(parsed)) parsed else null;
    }

    fn boolean(config: []const u8, key: []const u8) ?bool {
        const start = valueStart(config, key) orelse return null;
        if (std.mem.startsWith(u8, config[start..], "true")) return true;
        if (std.mem.startsWith(u8, config[start..], "false")) return false;
        return null;
    }

    fn setBool(config: []const u8, key: []const u8, value: *bool) void {
        if (boolean(config, key)) |v| value.* = v;
    }

    fn ratio(value: f32, allow_width: bool) f32 {
        if (!std.math.isFinite(value)) return 0.0;
        // Settings historically store spatial sliders as percentages, while
        // native callers may send a normalized ratio.
        const normalized = if (allow_width and value > 1.5) value / 100.0 else if (!allow_width and value > 1.0) value / 100.0 else value;
        return clampf(normalized, 0.0, if (allow_width) 1.5 else 1.0);
    }

    fn parseEqBands(self: *State, config: []const u8) void {
        const start_value = valueStart(config, "\"eq_bands\"") orelse return;
        if (config[start_value] != '[') return;
        var i = start_value + 1;
        var count: usize = 0;
        while (i < config.len and count < EQ_BANDS) {
            i = skipSpace(config, i);
            if (i >= config.len or config[i] == ']') break;
            var end = i;
            while (end < config.len and config[end] != ',' and config[end] != ']') : (end += 1) {}
            var trim_end = end;
            while (trim_end > i and (config[trim_end - 1] == ' ' or config[trim_end - 1] == '\n' or config[trim_end - 1] == '\r' or config[trim_end - 1] == '\t')) : (trim_end -= 1) {}
            if (trim_end > i) {
                const parsed: ?f32 = std.fmt.parseFloat(f32, config[i..trim_end]) catch null;
                if (parsed) |v| {
                    if (std.math.isFinite(v)) self.eq_bands[count] = clampf(v, -24.0, 24.0);
                }
            }
            count += 1;
            i = end;
            if (i < config.len and config[i] == ',') i += 1 else break;
        }
    }

    pub fn setConfig(self: *State, config: []const u8) void {
        // Unknown, missing, or malformed fields are ignored independently;
        // this preserves settings during rolling upgrades and bad user input.
        setBool(config, "\"eq_enabled\"", &self.eq_enabled);
        self.parseEqBands(config);
        setBool(config, "\"dynamic_bass\"", &self.dynamic_bass);
        setBool(config, "\"vocal_enhance\"", &self.vocal_enhance);
        setBool(config, "\"vocal_control\"", &self.vocal_control);
        setBool(config, "\"compressor_enabled\"", &self.compressor_enabled);
        setBool(config, "\"hearing_protection\"", &self.hearing_protection);
        setBool(config, "\"spatial_audio\"", &self.spatial_audio);

        if (number(config, "\"vocal_volume\"")) |v| {
            const norm = if (v > 2.0) v / 100.0 else v;
            self.vocal_volume = clampf(norm, 0.0, 2.0);
        }
        if (number(config, "\"spatial_width\"")) |v| self.spatial_width = clampf(if (v > 1.5) v / 100.0 else v, 0.5, 1.5);
        if (number(config, "\"spatial_depth\"")) |v| self.spatial_depth = ratio(v, false);
        if (number(config, "\"spatial_intensity\"")) |v| self.spatial_intensity = ratio(v, false);
        if (number(config, "\"spatial_externalization\"")) |v| self.spatial_externalization = ratio(v, false);
        if (number(config, "\"spatial_room\"")) |v| self.spatial_room = ratio(v, false);
        if (number(config, "\"spatial_reflections\"")) |v| self.spatial_reflections = ratio(v, false);
        if (number(config, "\"spatial_tail\"")) |v| self.spatial_tail = ratio(v, false);
        self.config_version +%= 1;
    }

    pub fn reset(self: *State) void {
        @memset(self.prev_samples, 0.0);
        @memset(self.eq_state, 0.0);
        @memset(self.bass_state, 0.0);
        @memset(self.compressor_envelope, 0.0);
        @memset(self.spatial_reflection, 0.0);
        self.vocal_bass_lp = 0.0;
        self.config_version = 0;
    }

    fn lowpassAlpha(self: *State, cutoff: f32) f32 {
        const fs = @as(f32, @floatFromInt(self.sample_rate));
        return clampf(1.0 - @exp(-2.0 * std.math.pi * cutoff / @max(fs, 8000.0)), 0.0001, 1.0);
    }

    fn eqSample(self: *State, channel: usize, input: f32) f32 {
        if (!self.eq_enabled) return input;
        var out = input;
        var band: usize = 0;
        while (band < EQ_BANDS) : (band += 1) {
            const cutoff = @min(EQ_FREQS[band], @as(f32, @floatFromInt(self.sample_rate)) * 0.45);
            const alpha = self.lowpassAlpha(@max(cutoff, 10.0));
            const pos = channel * EQ_BANDS + band;
            self.eq_state[pos] += alpha * (input - self.eq_state[pos]);
            const gain = @exp(clampf(self.eq_bands[band], -24.0, 24.0) * 0.11512925465) - 1.0;
            // Summed low-pass shelves are deliberately limited to avoid an
            // unstable resonator when adjacent bands are boosted together.
            out += self.eq_state[pos] * gain * 0.18;
        }
        return clampf(out, -4.0, 4.0);
    }

    fn processSpatial(self: *State, samples: []f32) void {
        // The browser implementation intentionally leaves mono/stereo alone.
        if (!self.spatial_audio or self.channels <= 2) return;
        const ch: usize = self.channels;
        const mid = (samples[0] + samples[1]) * 0.5;
        const side = (samples[0] - samples[1]) * 0.5;
        var extra: f32 = 0.0;
        var i: usize = 2;
        while (i < ch) : (i += 1) extra += samples[i];
        const extra_scale = self.spatial_depth * self.spatial_intensity * 0.08 / @as(f32, @floatFromInt(@max(ch - 2, 1)));
        const reflected = extra * extra_scale;
        const width = clampf(self.spatial_width, 0.5, 1.5);
        const external = 1.0 + 0.08 * self.spatial_externalization;
        samples[0] = clampf(mid * external + side * width + reflected, -4.0, 4.0);
        samples[1] = clampf(mid * external - side * width + reflected, -4.0, 4.0);
        while (i > 2) {
            i -= 1;
            // Keep rear/height channels bounded while adding only a small,
            // deterministic room/reflection contribution to their history.
            self.spatial_reflection[i] += 0.02 * self.spatial_tail * (samples[i] - self.spatial_reflection[i]);
            samples[i] = clampf(samples[i] * (1.0 - 0.08 * self.spatial_room) + self.spatial_reflection[i] * self.spatial_reflections * 0.04, -4.0, 4.0);
        }
    }

    pub fn process(self: *State, pcm: [*]u8, frames: u32) i32 {
        const ch: usize = self.channels;
        const sample_count = @as(usize, frames) * ch;
        if (sample_count == 0) return 0;
        const f32s: [*]f32 = @ptrCast(@alignCast(pcm));
        var frame: usize = 0;
        while (frame < @as(usize, frames)) : (frame += 1) {
            const base = frame * ch;
            var center: f32 = 0.0;
            var vocal_bass: f32 = 0.0;
            if (ch >= 2) {
                center = (f32s[base] + f32s[base + 1]) * 0.5;
                const v_alpha = self.lowpassAlpha(180.0);
                self.vocal_bass_lp += v_alpha * (center - self.vocal_bass_lp);
                vocal_bass = self.vocal_bass_lp;
            }
            var c: usize = 0;
            while (c < ch) : (c += 1) {
                var sample = f32s[base + c];
                if (!std.math.isFinite(sample)) sample = 0.0;
                sample = self.eqSample(c, sample);

                if (self.dynamic_bass) {
                    const alpha = self.lowpassAlpha(140.0);
                    self.bass_state[c] += alpha * (sample - self.bass_state[c]);
                    sample += self.bass_state[c] * 0.28;
                }

                // Band-focused Mid-Side vocal control: preserves stereo accompaniment
                // and low-end (<180Hz) bass/kick while scaling center-panned vocals
                // from 0% (karaoke instrumental) through 100% (original) to 200% (boost).
                if (self.vocal_control and ch == 2) {
                    const side = if (c == 0) (f32s[base] - f32s[base + 1]) * 0.5 else (f32s[base + 1] - f32s[base]) * 0.5;
                    const vocal_band = center - vocal_bass;
                    sample = vocal_bass + side + vocal_band * self.vocal_volume;
                } else if (self.vocal_enhance and ch == 2) {
                    sample = sample * 0.82 + center * (0.18 * self.vocal_volume);
                } else if (self.vocal_enhance and ch >= 2 and c == 2) {
                    sample *= 1.0 + 0.5 * self.vocal_volume;
                }

                if (self.compressor_enabled or self.hearing_protection) {
                    const level = @abs(sample);
                    const attack = self.lowpassAlpha(35.0);
                    const release = self.lowpassAlpha(5.0);
                    const a = if (level > self.compressor_envelope[c]) attack else release;
                    self.compressor_envelope[c] += a * (level - self.compressor_envelope[c]);
                    if (self.compressor_enabled and self.compressor_envelope[c] > 0.5) {
                        const over = self.compressor_envelope[c] - 0.5;
                        sample *= 0.5 / (0.5 + over * 0.25);
                    }
                    if (self.hearing_protection) sample = clampf(sample, -0.72, 0.72);
                }
                self.prev_samples[c] = sample;
                f32s[base + c] = sample;
            }
            processSpatial(self, f32s[base .. base + ch]);
            c = 0;
            while (c < ch) : (c += 1) {
                // Final bounded limiter also catches any accumulation from EQ
                // and spatial stages; NaN/Inf is always converted to silence.
                var sample = f32s[base + c];
                if (!std.math.isFinite(sample)) sample = 0.0;
                f32s[base + c] = clampf(sample, -1.0, 1.0);
            }
        }
        return 0;
    }
};

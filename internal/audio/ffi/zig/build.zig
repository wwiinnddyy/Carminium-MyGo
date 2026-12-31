const std = @import("std");
const builtin = @import("builtin");

pub fn build(b: *std.Build) void {
    const target = b.standardTargetOptions(.{});
    const optimize = b.standardOptimizeOption(.{});
    const mod = b.createModule(.{
        .root_source_file = b.path("carminium_audio.zig"),
        .target = target,
        .optimize = optimize,
    });
    mod.addCSourceFile(.{ .file = b.path("miniaudio_impl.c"), .flags = &.{"-std=c11", "-DMA_NO_ENCODING", "-DMA_NO_GENERATION", "-DMA_NO_DECODING"} });
    mod.addIncludePath(b.path("."));
    mod.link_libc = true;
    const os = target.result.os.tag;
    if (os == .windows) {
        mod.linkSystemLibrary("ole32", .{}); mod.linkSystemLibrary("ksuser", .{});
        mod.linkSystemLibrary("avrt", .{}); mod.linkSystemLibrary("winmm", .{});
    } else if (os == .linux) {
        // mygo builds Linux libraries with an explicit glibc version, such as
        // x86_64-linux-gnu.2.28, which makes Zig treat the target as cross and
        // search no host library directories. Name the multiarch directories
        // where the -dev packages put libasound.so and libpulse.so.
        const lib_dir: ?[]const u8 = switch (target.result.cpu.arch) {
            .x86_64 => "/usr/lib/x86_64-linux-gnu",
            .aarch64 => "/usr/lib/aarch64-linux-gnu",
            .arm => "/usr/lib/arm-linux-gnueabihf",
            else => null,
        };
        if (lib_dir) |d| mod.addLibraryPath(.{ .cwd_relative = d });
        mod.addLibraryPath(.{ .cwd_relative = "/usr/lib64" });
        mod.addLibraryPath(.{ .cwd_relative = "/usr/lib" });
        mod.linkSystemLibrary("asound", .{}); mod.linkSystemLibrary("pulse", .{});
        mod.linkSystemLibrary("m", .{}); mod.linkSystemLibrary("dl", .{}); mod.linkSystemLibrary("pthread", .{});
    } else if (os == .macos) {
        mod.linkFramework("CoreAudio", .{}); mod.linkFramework("AudioToolbox", .{});
        mod.linkFramework("CoreFoundation", .{}); mod.linkSystemLibrary("pthread", .{});
        // Zig does not find the macOS SDK by itself when mygo passes an
        // explicit target: ask xcrun for it, unless -Dmacos-sdk says otherwise.
        var sdk = b.option([]const u8, "macos-sdk", "Path to the macOS SDK");
        if (sdk == null and builtin.os.tag == .macos) {
            const out = b.run(&.{ "xcrun", "--show-sdk-path" });
            sdk = std.mem.trim(u8, out, " \t\r\n");
        }
        if (sdk) |s| {
            mod.addSystemIncludePath(.{ .cwd_relative = b.fmt("{s}/usr/include", .{s}) });
            mod.addLibraryPath(.{ .cwd_relative = b.fmt("{s}/usr/lib", .{s}) });
            mod.addSystemFrameworkPath(.{ .cwd_relative = b.fmt("{s}/System/Library/Frameworks", .{s}) });
        }
    }
    mod.addCMacro("MA_NO_ENCODING", ""); mod.addCMacro("MA_NO_GENERATION", ""); mod.addCMacro("MA_NO_DECODING", "");
    const lib = b.addLibrary(.{ .name = "carminium_audio", .root_module = mod, .linkage = .dynamic });
    b.installArtifact(lib);
}

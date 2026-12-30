// Package i18n provides 8-locale translations matching Project-Carminium/web/i18n.js
// (zh-CN, zh-TW, zh-HK, ja, ko, en, fr, ru).
package i18n

import "strings"

var catalog = map[string]map[string]string{
	"zh-CN": {
		"nav.discover": "发现", "nav.roam": "漫游", "nav.music": "音乐", "nav.albums": "专辑",
		"nav.artists": "艺术家", "nav.folders": "媒体库", "nav.history": "历史", "nav.liked": "喜爱",
		"nav.playlists": "歌单", "nav.search": "搜索", "nav.settings": "设置", "nav.about": "关于",
		"page.all_music": "所有音乐", "page.albums": "专辑", "page.artists": "艺术家",
		"page.folders": "媒体库", "page.history": "播放历史", "page.liked": "喜爱的音乐",
		"page.playlists": "歌单", "page.search": "搜索", "page.settings": "设置",
		"btn.play_all": "全部播放", "btn.play": "播放", "btn.add_library": "添加媒体库",
		"btn.new_playlist": "新建歌单", "btn.rename": "重命名", "btn.delete": "删除",
		"btn.clear": "清空", "btn.cancel": "取消", "btn.confirm": "确定", "btn.save": "保存",
		"btn.close": "关闭", "btn.next": "下一步", "btn.prev": "上一步", "btn.skip": "跳过",
		"btn.start_using": "开始使用", "btn.batch_select": "批量选择", "btn.filter": "筛选排除",
		"tab.tracks": "曲目", "tab.albums": "专辑", "tab.artists": "艺术家",
		"tab.songs": "歌曲", "tab.bio": "简介", "tab.queue": "播放队列", "tab.lyrics": "歌词", "tab.info": "音乐信息",
		"set.general": "常规设置", "set.appearance": "外观设置", "set.playback": "播放与音频",
		"set.lyrics": "歌词设置", "set.shortcuts": "快捷键", "set.gamepad": "游戏手柄",
		"set.integration": "系统集成", "set.storage": "内存和存储", "set.other": "其他设置", "set.about": "关于与更新",
		"status.ready": "就绪", "status.not_playing": "未在播放",
		"ctx.play_now": "立即播放", "ctx.play_next": "下一首播放", "ctx.add_queue": "添加到播放队列",
		"ctx.like": "添加到喜爱", "ctx.unlike": "取消喜爱", "ctx.add_playlist": "添加到歌单",
		"ctx.view_album": "查看专辑", "ctx.view_artist": "查看艺术家", "ctx.view_cover": "查看专辑封面",
		"ctx.reveal": "在文件资源管理器中显示", "ctx.tag_editor": "编辑标签", "ctx.file_info": "文件信息",
	},
	"zh-TW": {
		"nav.discover": "探索", "nav.roam": "漫遊", "nav.music": "音樂", "nav.albums": "專輯",
		"nav.artists": "演出者", "nav.folders": "媒體庫", "nav.history": "歷史", "nav.liked": "喜愛",
		"nav.playlists": "播放清單", "nav.search": "搜尋", "nav.settings": "設定", "nav.about": "關於",
		"page.all_music": "所有音樂", "page.albums": "專輯", "page.artists": "演出者",
		"page.folders": "媒體庫", "page.history": "播放歷史", "page.liked": "喜愛的音樂",
		"page.playlists": "播放清單", "page.search": "搜尋", "page.settings": "設定",
		"btn.play_all": "全部播放", "btn.play": "播放", "btn.add_library": "新增媒體庫",
		"btn.new_playlist": "建立清單", "btn.rename": "重新命名", "btn.delete": "刪除",
		"btn.clear": "清除", "btn.cancel": "取消", "btn.confirm": "確定", "btn.save": "儲存",
		"btn.close": "關閉", "btn.next": "下一步", "btn.prev": "上一步", "btn.skip": "略過",
		"btn.start_using": "開始使用", "btn.batch_select": "批次選取", "btn.filter": "篩選排除",
		"tab.tracks": "曲目", "tab.albums": "專輯", "tab.artists": "演出者",
		"tab.songs": "歌曲", "tab.bio": "簡介", "tab.queue": "播放佇列", "tab.lyrics": "歌詞", "tab.info": "音樂資訊",
		"set.general": "一般設定", "set.appearance": "外觀設定", "set.playback": "播放與音訊",
		"set.lyrics": "歌詞設定", "set.shortcuts": "快速鍵", "set.gamepad": "遊戲控制器",
		"set.integration": "系統整合", "set.storage": "記憶體與儲存", "set.other": "其他設定", "set.about": "關於與更新",
		"status.ready": "就緒", "status.not_playing": "未在播放",
		"ctx.play_now": "立即播放", "ctx.play_next": "下一首播放", "ctx.add_queue": "加入播放佇列",
		"ctx.like": "加入喜愛", "ctx.unlike": "取消喜愛", "ctx.add_playlist": "加入播放清單",
		"ctx.view_album": "檢視專輯", "ctx.view_artist": "檢視演出者", "ctx.view_cover": "檢視專輯封面",
		"ctx.reveal": "在檔案總管中顯示", "ctx.tag_editor": "編輯標籤", "ctx.file_info": "檔案資訊",
	},
	"zh-HK": {
		"nav.discover": "探索", "nav.roam": "漫遊", "nav.music": "音樂", "nav.albums": "專輯",
		"nav.artists": "演出者", "nav.folders": "媒體庫", "nav.history": "歷史", "nav.liked": "喜愛",
		"nav.playlists": "播放清單", "nav.search": "搜尋", "nav.settings": "設定", "nav.about": "關於",
		"page.all_music": "所有音樂", "page.albums": "專輯", "page.artists": "演出者",
		"page.folders": "媒體庫", "page.history": "播放歷史", "page.liked": "喜愛的音樂",
		"page.playlists": "播放清單", "page.search": "搜尋", "page.settings": "設定",
		"btn.play_all": "全部播放", "btn.play": "播放", "btn.add_library": "新增媒體庫",
		"btn.new_playlist": "建立清單", "btn.rename": "重新命名", "btn.delete": "刪除",
		"btn.clear": "清除", "btn.cancel": "取消", "btn.confirm": "確定", "btn.save": "儲存",
		"btn.close": "關閉", "btn.next": "下一步", "btn.prev": "上一步", "btn.skip": "略過",
		"btn.start_using": "開始使用", "btn.batch_select": "批次選取", "btn.filter": "篩選排除",
		"tab.tracks": "曲目", "tab.albums": "專輯", "tab.artists": "演出者",
		"tab.songs": "歌曲", "tab.bio": "簡介", "tab.queue": "播放佇列", "tab.lyrics": "歌詞", "tab.info": "音樂資訊",
		"set.general": "一般設定", "set.appearance": "外觀設定", "set.playback": "播放與音訊",
		"set.lyrics": "歌詞設定", "set.shortcuts": "快速鍵", "set.gamepad": "遊戲控制器",
		"set.integration": "系統整合", "set.storage": "記憶體與儲存", "set.other": "其他設定", "set.about": "關於與更新",
		"status.ready": "就緒", "status.not_playing": "未在播放",
		"ctx.play_now": "立即播放", "ctx.play_next": "下一首播放", "ctx.add_queue": "加入播放佇列",
		"ctx.like": "加入喜愛", "ctx.unlike": "取消喜愛", "ctx.add_playlist": "加入播放清單",
		"ctx.view_album": "檢視專輯", "ctx.view_artist": "檢視演出者", "ctx.view_cover": "檢視專輯封面",
		"ctx.reveal": "在檔案總管中顯示", "ctx.tag_editor": "編輯標籤", "ctx.file_info": "檔案資訊",
	},
	"ko": {
		"nav.discover": "발견", "nav.roam": "로밍", "nav.music": "음악", "nav.albums": "앨범",
		"nav.artists": "아티스트", "nav.folders": "라이브러리", "nav.history": "기록", "nav.liked": "좋아요",
		"nav.playlists": "재생목록", "nav.search": "검색", "nav.settings": "설정", "nav.about": "정보",
		"page.all_music": "모든 음악", "page.albums": "앨범", "page.artists": "아티스트",
		"page.folders": "미디어 라이브러리", "page.history": "재생 기록", "page.liked": "좋아요한 음악",
		"page.playlists": "재생목록", "page.search": "검색", "page.settings": "설정",
		"btn.play_all": "모두 재생", "btn.play": "재생", "btn.add_library": "라이브러리 추가",
		"btn.new_playlist": "새 재생목록", "btn.rename": "이름 바꾸기", "btn.delete": "삭제",
		"btn.clear": "지우기", "btn.cancel": "취소", "btn.confirm": "확인", "btn.save": "저장",
		"btn.close": "닫기", "btn.next": "다음", "btn.prev": "이전", "btn.skip": "건너뛰기",
		"btn.start_using": "시작하기", "btn.batch_select": "다중 선택", "btn.filter": "제외 필터",
		"tab.tracks": "트랙", "tab.albums": "앨범", "tab.artists": "아티스트",
		"tab.songs": "노래", "tab.bio": "소개", "tab.queue": "대기열", "tab.lyrics": "가사", "tab.info": "트랙 정보",
		"set.general": "일반", "set.appearance": "모양", "set.playback": "재생 및 오디오",
		"set.lyrics": "가사", "set.shortcuts": "단축키", "set.gamepad": "게임패드",
		"set.integration": "시스템 연동", "set.storage": "메모리 및 저장소", "set.other": "기타", "set.about": "정보 및 업데이트",
		"status.ready": "준비됨", "status.not_playing": "재생 중 아님",
		"ctx.play_now": "지금 재생", "ctx.play_next": "다음에 재생", "ctx.add_queue": "대기열에 추가",
		"ctx.like": "좋아요에 추가", "ctx.unlike": "좋아요 취소", "ctx.add_playlist": "재생목록에 추가",
		"ctx.view_album": "앨범 보기", "ctx.view_artist": "아티스트 보기", "ctx.view_cover": "앨범 아트 보기",
		"ctx.reveal": "탐색기에서 표시", "ctx.tag_editor": "태그 편집", "ctx.file_info": "파일 정보",
	},
	"fr": {
		"nav.discover": "Découvrir", "nav.roam": "Exploration", "nav.music": "Musique", "nav.albums": "Albums",
		"nav.artists": "Artistes", "nav.folders": "Bibliothèque", "nav.history": "Historique", "nav.liked": "Favoris",
		"nav.playlists": "Playlists", "nav.search": "Rechercher", "nav.settings": "Paramètres", "nav.about": "À propos",
		"page.all_music": "Toute la musique", "page.albums": "Albums", "page.artists": "Artistes",
		"page.folders": "Médiathèque", "page.history": "Historique", "page.liked": "Titres aimés",
		"page.playlists": "Playlists", "page.search": "Rechercher", "page.settings": "Paramètres",
		"btn.play_all": "Tout lire", "btn.play": "Lire", "btn.add_library": "Ajouter une source",
		"btn.new_playlist": "Nouvelle playlist", "btn.rename": "Renommer", "btn.delete": "Supprimer",
		"btn.clear": "Effacer", "btn.cancel": "Annuler", "btn.confirm": "Confirmer", "btn.save": "Enregistrer",
		"btn.close": "Fermer", "btn.next": "Suivant", "btn.prev": "Précédent", "btn.skip": "Passer",
		"btn.start_using": "Commencer", "btn.batch_select": "Sélection multiple", "btn.filter": "Filtre d'exclusion",
		"tab.tracks": "Titres", "tab.albums": "Albums", "tab.artists": "Artistes",
		"tab.songs": "Chansons", "tab.bio": "Bio", "tab.queue": "File d'attente", "tab.lyrics": "Paroles", "tab.info": "Infos",
		"set.general": "Général", "set.appearance": "Apparence", "set.playback": "Lecture et audio",
		"set.lyrics": "Paroles", "set.shortcuts": "Raccourcis", "set.gamepad": "Manette",
		"set.integration": "Intégration", "set.storage": "Mémoire et stockage", "set.other": "Autres", "set.about": "À propos",
		"status.ready": "Prêt", "status.not_playing": "Arrêté",
		"ctx.play_now": "Lire maintenant", "ctx.play_next": "Lire ensuite", "ctx.add_queue": "Ajouter à la file",
		"ctx.like": "Ajouter aux favoris", "ctx.unlike": "Retirer des favoris", "ctx.add_playlist": "Ajouter à une playlist",
		"ctx.view_album": "Voir l'album", "ctx.view_artist": "Voir l'artiste", "ctx.view_cover": "Voir la pochette",
		"ctx.reveal": "Afficher dans l'Explorateur", "ctx.tag_editor": "Éditer les tags", "ctx.file_info": "Infos du fichier",
	},
	"ja": {
		"nav.discover": "発見", "nav.roam": "ローム", "nav.music": "ミュージック", "nav.albums": "アルバム",
		"nav.artists": "アーティスト", "nav.folders": "ライブラリ", "nav.history": "履歴", "nav.liked": "お気に入り",
		"nav.playlists": "プレイリスト", "nav.search": "検索", "nav.settings": "設定", "nav.about": "情報",
		"page.all_music": "すべての曲", "page.albums": "アルバム", "page.artists": "アーティスト",
		"page.folders": "ライブラリ", "page.history": "再生履歴", "page.liked": "お気に入り",
		"page.playlists": "プレイリスト", "page.search": "検索", "page.settings": "設定",
		"btn.play_all": "すべて再生", "btn.play": "再生", "btn.add_library": "ライブラリを追加",
		"btn.new_playlist": "新規プレイリスト", "btn.rename": "名前を変更", "btn.delete": "削除",
		"btn.clear": "クリア", "btn.cancel": "キャンセル", "btn.confirm": "OK", "btn.save": "保存",
		"btn.close": "閉じる", "btn.next": "次へ", "btn.prev": "戻る", "btn.skip": "スキップ",
		"btn.start_using": "はじめる", "btn.batch_select": "複数選択", "btn.filter": "除外フィルター",
		"tab.tracks": "トラック", "tab.albums": "アルバム", "tab.artists": "アーティスト",
		"tab.songs": "曲", "tab.bio": "プロフィール", "tab.queue": "キュー", "tab.lyrics": "歌詞", "tab.info": "曲情報",
		"set.general": "一般", "set.appearance": "外観", "set.playback": "再生とオーディオ",
		"set.lyrics": "歌詞", "set.shortcuts": "ショートカット", "set.gamepad": "ゲームパッド",
		"set.integration": "システム連携", "set.storage": "メモリとストレージ", "set.other": "その他", "set.about": "このアプリについて",
		"status.ready": "準備完了", "status.not_playing": "再生していません",
		"ctx.play_now": "今すぐ再生", "ctx.play_next": "次に再生", "ctx.add_queue": "キューに追加",
		"ctx.like": "お気に入りに追加", "ctx.unlike": "お気に入りから削除", "ctx.add_playlist": "プレイリストに追加",
		"ctx.view_album": "アルバムを表示", "ctx.view_artist": "アーティストを表示", "ctx.view_cover": "ジャケットを表示",
		"ctx.reveal": "エクスプローラーで表示", "ctx.tag_editor": "タグを編集", "ctx.file_info": "ファイル情報",
	},
	"en": {
		"nav.discover": "Discover", "nav.roam": "Roam", "nav.music": "Music", "nav.albums": "Albums",
		"nav.artists": "Artists", "nav.folders": "Library", "nav.history": "History", "nav.liked": "Liked",
		"nav.playlists": "Playlists", "nav.search": "Search", "nav.settings": "Settings", "nav.about": "About",
		"page.all_music": "All Music", "page.albums": "Albums", "page.artists": "Artists",
		"page.folders": "Media Library", "page.history": "History", "page.liked": "Liked Music",
		"page.playlists": "Playlists", "page.search": "Search", "page.settings": "Settings",
		"btn.play_all": "Play All", "btn.play": "Play", "btn.add_library": "Add Library",
		"btn.new_playlist": "New Playlist", "btn.rename": "Rename", "btn.delete": "Delete",
		"btn.clear": "Clear", "btn.cancel": "Cancel", "btn.confirm": "Confirm", "btn.save": "Save",
		"btn.close": "Close", "btn.next": "Next", "btn.prev": "Back", "btn.skip": "Skip",
		"btn.start_using": "Get Started", "btn.batch_select": "Multi-Select", "btn.filter": "Exclude Filter",
		"tab.tracks": "Tracks", "tab.albums": "Albums", "tab.artists": "Artists",
		"tab.songs": "Songs", "tab.bio": "Bio", "tab.queue": "Queue", "tab.lyrics": "Lyrics", "tab.info": "Track Info",
		"set.general": "General", "set.appearance": "Appearance", "set.playback": "Playback & Audio",
		"set.lyrics": "Lyrics", "set.shortcuts": "Shortcuts", "set.gamepad": "Gamepad",
		"set.integration": "Integration", "set.storage": "Memory & Storage", "set.other": "Other", "set.about": "About & Updates",
		"status.ready": "Ready", "status.not_playing": "Not Playing",
		"ctx.play_now": "Play Now", "ctx.play_next": "Play Next", "ctx.add_queue": "Add to Queue",
		"ctx.like": "Add to Liked", "ctx.unlike": "Remove from Liked", "ctx.add_playlist": "Add to Playlist",
		"ctx.view_album": "View Album", "ctx.view_artist": "View Artist", "ctx.view_cover": "View Album Art",
		"ctx.reveal": "Show in Explorer", "ctx.tag_editor": "Edit Tags", "ctx.file_info": "File Info",
	},
	"ru": {
		"nav.discover": "Обзор", "nav.roam": "Поток", "nav.music": "Музыка", "nav.albums": "Альбомы",
		"nav.artists": "Исполнители", "nav.folders": "Медиатека", "nav.history": "История", "nav.liked": "Любимое",
		"nav.playlists": "Плейлисты", "nav.search": "Поиск", "nav.settings": "Настройки", "nav.about": "О программе",
		"page.all_music": "Вся музыка", "page.albums": "Альбомы", "page.artists": "Исполнители",
		"page.folders": "Медиатека", "page.history": "История", "page.liked": "Любимая музыка",
		"page.playlists": "Плейлисты", "page.search": "Поиск", "page.settings": "Настройки",
		"btn.play_all": "Играть всё", "btn.play": "Играть", "btn.add_library": "Добавить источник",
		"btn.new_playlist": "Новый плейлист", "btn.rename": "Переименовать", "btn.delete": "Удалить",
		"btn.clear": "Очистить", "btn.cancel": "Отмена", "btn.confirm": "ОК", "btn.save": "Сохранить",
		"btn.close": "Закрыть", "btn.next": "Далее", "btn.prev": "Назад", "btn.skip": "Пропустить",
		"btn.start_using": "Начать", "btn.batch_select": "Выбрать", "btn.filter": "Исключить",
		"tab.tracks": "Треки", "tab.albums": "Альбомы", "tab.artists": "Исполнители",
		"tab.songs": "Песни", "tab.bio": "Об артисте", "tab.queue": "Очередь", "tab.lyrics": "Текст", "tab.info": "О треке",
		"set.general": "Общие", "set.appearance": "Внешний вид", "set.playback": "Воспроизведение",
		"set.lyrics": "Тексты песен", "set.shortcuts": "Клавиши", "set.gamepad": "Геймпад",
		"set.integration": "Интеграция", "set.storage": "Память и кэш", "set.other": "Прочее", "set.about": "О программе",
		"status.ready": "Готово", "status.not_playing": "Не воспроизводится",
		"ctx.play_now": "Воспроизвести", "ctx.play_next": "Играть следующим", "ctx.add_queue": "В очередь",
		"ctx.like": "В любимое", "ctx.unlike": "Убрать из любимого", "ctx.add_playlist": "В плейлист",
		"ctx.view_album": "Открыть альбом", "ctx.view_artist": "Открыть артиста", "ctx.view_cover": "Обложка",
		"ctx.reveal": "Показать в проводнике", "ctx.tag_editor": "Редактор тегов", "ctx.file_info": "Свойства файла",
	},
}

// T resolves a localized string for lang, checking legacy shorthand keys and
// the upstream Project-Carminium catalog across all eight locales,
// falling back to zh-CN then key.
func T(lang, key string) string {
	lang = normalize(lang)
	if m, ok := catalog[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if m, ok := upstreamCatalog[lang]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if lang == "zh-HK" {
		if v, ok := upstreamCatalog["zh-TW"][key]; ok {
			return v
		}
		if v, ok := catalog["zh-TW"][key]; ok {
			return v
		}
	}
	if v, ok := catalog["zh-CN"][key]; ok {
		return v
	}
	if v, ok := upstreamCatalog["zh-CN"][key]; ok {
		return v
	}
	return key
}

// Tf resolves a localized template string and replaces {placeholder} tokens.
func Tf(lang, key string, args map[string]string) string {
	out := T(lang, key)
	for k, v := range args {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func normalize(lang string) string {
	l := strings.TrimSpace(lang)
	switch l {
	case "zh-CN", "zh-TW", "zh-HK", "ja", "ko", "en", "fr", "ru":
		return l
	}
	low := strings.ToLower(l)
	switch {
	case strings.HasPrefix(low, "zh-hk"):
		return "zh-HK"
	case strings.HasPrefix(low, "zh-tw"):
		return "zh-TW"
	case strings.HasPrefix(low, "ja"):
		return "ja"
	case strings.HasPrefix(low, "ko"):
		return "ko"
	case strings.HasPrefix(low, "en"):
		return "en"
	case strings.HasPrefix(low, "fr"):
		return "fr"
	case strings.HasPrefix(low, "ru"):
		return "ru"
	default:
		return "zh-CN"
	}
}

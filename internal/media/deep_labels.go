package media

// Readable names for the engine's labels, used in the exported report. The
// values are what rea-video reports (see its classify.py, transitions.py and
// features.py); the web UI carries the same names and explanations in its
// locale files. A value this table does not know is written as it came, so a
// newer engine never loses information in an export.
var productionNames = map[string]string{
	"live_action":    "实拍",
	"ai_video":       "AI 生成视频",
	"avatar":         "数字人口播",
	"cg_3d":          "3D 渲染",
	"code_render":    "代码/模板渲染",
	"screen_capture": "屏幕录制/截图",
	"still_motion":   "静态图 + 推拉动效",
	"static_hold":    "静帧停留",
	"anim_2d":        "2D 动画",
	"stop_motion":    "定格动画",
	"film_footage":   "影视片段",
}

var transitionNames = map[string]string{
	"cut": "硬切", "jump": "跳切", "flash": "闪白", "fade": "淡入淡出", "dissolve": "叠化",
	"wipe": "划像", "slide": "滑动", "zoom": "缩放转场", "whip": "甩镜", "spin": "旋转",
	"blur": "模糊转场", "glitch": "故障特效", "shake": "抖动", "effect": "特效转场",
}

var cameraNames = map[string]string{
	"static":                     "固定机位",
	"static_with_subject_motion": "机位固定，画面中有物体在动",
	"planar_zoom_pan":            "平面推拉摇移",
	"handheld_like":              "手持感",
	"smooth_move":                "平滑运镜",
}

func nameOf(table map[string]string, value string) string {
	if name, ok := table[value]; ok {
		return name
	}
	return value
}

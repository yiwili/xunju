package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

type housingAISelection struct {
	rows      []M
	demo      bool
	revisions map[string]string
}

func housingAIRowVersion(row M) string {
	trip := Obj(row["trip"])
	return strings.Join([]string{S(row["revision"]), S(trip["minutes"]), S(trip["estimated"])}, "/")
}

// The allowlist is independent of future fields added to a listing. Even a
// pasted title or a picture caption can contain contacts or instructions.
func housingAIPublicRow(row M) M {
	out := M{}
	for k, limit := range map[string]float64{"rent": 1000000, "area": 10000, "rooms": 80} {
		n := Num(row[k])
		if n > 0 && n <= limit && (k != "rooms" || n == math.Trunc(n)) {
			out[k] = n
		}
	}
	if city := S(row["city"]); housingAIKnownCity(city) {
		out["city"] = city
	}
	if district := S(row["district"]); housingAIDistrictOK(district) {
		out["district"] = district
	}
	if kind := S(row["kind"]); housingKinds[kind] && kind != "不限" {
		out["kind"] = kind
	}
	if layout := S(row["layout"]); layout != "" && housingAIRooms.FindString(layout) == layout {
		parts := housingAIRooms.FindStringSubmatch(layout)
		if Num(out["rooms"]) == 0 || Num(out["rooms"]) == housingAIParseNumber(parts[1]) {
			out["layout"] = layout
		}
	}
	tags := []string{}
	for _, word := range Texts(row["tags"]) {
		if slices.Contains(housingAITags, word) && !slices.Contains(tags, word) {
			tags = append(tags, word)
		}
		if len(tags) == 8 {
			break
		}
	}
	if len(tags) > 0 {
		out["tags"] = tags
	}
	trip := Obj(row["trip"])
	if minutes := Int(trip["minutes"]); minutes > 0 && minutes <= 1440 {
		out["minutes"] = minutes
		estimated, known := trip["estimated"].(bool)
		out["estimated"] = !known || estimated
	}
	return out
}

func (h *Housing) housingAIWritingPlan(in M) (housingAIPlan, error) {
	compare := S(in["type"]) == "ai.compare"
	switch in["ids"].(type) {
	case nil, []string, []any:
	default:
		return housingAIPlan{}, E(400, "请用房源编号列表选择房源")
	}
	ids := Texts(in["ids"])
	if len(ids) != len(List(in["ids"])) || len(ids) > 4 || compare && len(ids) < 1 {
		return housingAIPlan{}, E(400, "请选择 1 至 4 套有效房源进行比较，起草文案时也可不选")
	}
	sel := housingAISelection{revisions: map[string]string{}}
	for i, id := range ids {
		if id == "" || len(id) > 128 {
			return housingAIPlan{}, E(400, "所选房源编号无效")
		}
		if _, exists := sel.revisions[id]; exists {
			return housingAIPlan{}, E(400, "请移除重复选择的房源")
		}
		row := h.Listing(id)
		if row == nil {
			return housingAIPlan{}, E(404, "未找到所选房源，请刷新后重试")
		}
		demo := B(row["demo"])
		if i > 0 && demo != sel.demo {
			return housingAIPlan{}, E(400, "请分开比较示例和真实房源")
		}
		if demo && !compare {
			return housingAIPlan{}, E(400, "示例房源不能用于生成发布文案，请移除后再试")
		}
		sel.demo = demo
		sel.revisions[id] = housingAIRowVersion(row)
		sel.rows = append(sel.rows, housingAIPublicRow(row))
	}
	if compare {
		return sel.compare(), nil
	}
	return sel.draft(in)
}

func (sel housingAISelection) remoteRows(includeTrip bool) []M {
	rows := []M{}
	// Stable aliases let the model tell same-district choices apart without
	// transferring a location from an arbitrary text field.
	districts := map[string]int{}
	for _, src := range sel.rows {
		row := Clone(src)
		if district := S(row["district"]); district != "" {
			k := S(row["city"]) + "/" + district
			if districts[k] == 0 {
				districts[k] = len(districts) + 1
			}
			row["district"] = fmt.Sprintf("片区%d", districts[k])
		}
		if !includeTrip {
			delete(row, "minutes")
			delete(row, "estimated")
		}
		rows = append(rows, row)
	}
	return rows
}

var housingAIQuestions = map[string]string{
	"费用": "月租、押金、付款周期和退押条件分别是什么？水电、物业、网络及中介费如何计收？",
	"租约": "能否核验出租人身份和出租权？最短租期、续租和提前解约如何约定？",
	"通勤": "能否确认附近的公交站或地铁口，方便在工作日高峰实测门到门时间？",
	"面积": "标注的是建筑面积还是可独立使用的面积？方便提供户型图吗？",
	"看房": "房源目前还在出租吗？什么时候可以实地看房，最早何时能入住？",
	"转租": "原房东是否书面同意转租，剩余租期、押金和交接手续如何处理？",
	"合租": "目前有几位合住人，卫生间、公共区域和水电费怎样分配？",
	"养宠": "允许养哪类宠物，有没有额外费用或需要写入合同的约定？",
	"设施": "能否现场检查采光、夜间噪音、热水和家电，并核对维修责任？",
}

func housingAIQuestionTopics(rows []M, transfer bool) []string {
	topics := []string{}
	add := func(v string) {
		if !slices.Contains(topics, v) {
			topics = append(topics, v)
		}
	}
	if transfer {
		add("转租")
	}
	for _, row := range rows {
		if Num(row["rent"]) == 0 {
			add("费用")
		}
		if Num(row["area"]) == 0 {
			add("面积")
		}
		if row["minutes"] == nil || B(row["estimated"]) {
			add("通勤")
		}
		if kind := S(row["kind"]); kind == "合租" || kind == "转租" {
			add(kind)
		}
		if strings.ContainsAny(strings.Join(Texts(row["tags"]), ""), "宠猫狗") {
			add("养宠")
		}
	}
	for _, key := range []string{"费用", "租约", "看房", "设施", "通勤", "面积"} {
		add(key)
	}
	return topics
}

// Let the model choose useful questions and a comparison focus. All prices,
// relative rankings and commute caveats are computed from the selected rows.
func (sel housingAISelection) compare() housingAIPlan {
	topics := housingAIQuestionTopics(sel.rows, false)
	render := func(focus string, keys []string) M {
		checks := []string{}
		for _, k := range append(slices.Clone(keys), topics...) {
			q := housingAIQuestions[k]
			if q != "" && !slices.Contains(checks, q) {
				checks = append(checks, q)
			}
			if len(checks) == 6 {
				break
			}
		}
		lines := []string{}
		if sel.demo {
			lines = append(lines, "示例房源为虚构数据，仅供体验。")
		}
		for i, row := range sel.rows {
			parts := []string{fmt.Sprintf("第%d套", i+1)}
			for _, v := range []string{S(row["city"]) + S(row["district"]), S(row["kind"]), housingAIRoomLabel(row)} {
				if v != "" {
					parts = append(parts, v)
				}
			}
			if row["rent"] != nil {
				parts = append(parts, "月租 "+S(row["rent"])+" 元")
			} else {
				parts = append(parts, "月租待核实")
			}
			if row["area"] != nil {
				parts = append(parts, S(row["area"])+"㎡")
			} else {
				parts = append(parts, "面积待核实")
			}
			if row["minutes"] == nil {
				parts = append(parts, "通勤暂无数据")
			} else if B(row["estimated"]) {
				parts = append(parts, "通勤估算约 "+S(row["minutes"])+" 分钟")
			} else {
				parts = append(parts, "路线规划约 "+S(row["minutes"])+" 分钟")
			}
			if tags := Texts(row["tags"]); len(tags) > 0 {
				parts = append(parts, strings.Join(tags, "、"))
			}
			lines = append(lines, strings.Join(parts, " · "))
		}
		for _, name := range housingAIFirst(focus, []string{"月租", "面积", "通勤"}) {
			if line := housingAIContrast(sel.rows, name); line != "" {
				lines = append(lines, line)
			}
		}
		return M{"text": strings.Join(lines, "\n"), "checks": checks, "demo": sel.demo}
	}
	plan := housingAIPlan{local: render("月租", nil), revisions: sel.revisions,
		input:       M{"房源": sel.remoteRows(true), "可选问题": topics, "示例": sel.demo},
		instruction: `根据差异和缺失项，挑选最有助于决策的比较重点及要向房东核实的问题。estimated 为 true 的通勤是估算值。只输出 JSON {"focus":"月租","checks":["费用","通勤","看房"]}。focus 可选月租、面积、通勤。checks 只可使用可选问题中的词，按优先级选 1 到 6 个。`}
	plan.apply = func(raw string) M {
		reply := housingAIObject(raw)
		focus := S(reply["focus"])
		keys := Texts(reply["checks"])
		if reply == nil {
			words := strings.FieldsFunc(raw, func(c rune) bool { return strings.ContainsRune("，,、\n ；;。", c) })
			if len(words) < 2 {
				return nil
			}
			focus, keys = words[0], words[1:]
		} else if len(keys) != len(List(reply["checks"])) {
			return nil
		}
		if !slices.Contains([]string{"月租", "面积", "通勤"}, focus) || len(keys) < 1 || len(keys) > 6 {
			return nil
		}
		for _, key := range keys {
			if !slices.Contains(topics, key) {
				return nil
			}
		}
		return render(focus, keys)
	}
	return plan
}

func housingAIContrast(rows []M, name string) string {
	key := map[string]string{"月租": "rent", "面积": "area", "通勤": "minutes"}[name]
	low, high, known := 0, 0, 0
	estimated := false
	for i, row := range rows {
		n := Num(row[key])
		if n <= 0 {
			continue
		}
		if known == 0 || n < Num(rows[low][key]) {
			low = i
		}
		if known == 0 || n > Num(rows[high][key]) {
			high = i
		}
		if key == "minutes" && B(row["estimated"]) {
			estimated = true
		}
		known++
	}
	if known < 2 {
		return ""
	}
	gap := math.Round((Num(rows[high][key])-Num(rows[low][key]))*100) / 100
	if gap == 0 {
		return ""
	}
	unit, how := "元", "低"
	if key == "area" {
		unit, how, low, high = "㎡", "大", high, low
	}
	if key == "minutes" {
		unit, how = "分钟", "短约 "
	}
	extra := ""
	if estimated {
		extra = "通勤含估算值，请在高峰时段实测。"
	}
	return fmt.Sprintf("第%d套比第%d套%s%s%s%s。%s", low+1, high+1, name, how, S(gap), unit, extra)
}

func housingAIRoomLabel(row M) string {
	if layout := S(row["layout"]); layout != "" {
		return layout
	}
	if rooms := Int(row["rooms"]); rooms > 0 {
		return fmt.Sprintf("%d室", rooms)
	}
	return ""
}

func housingAIFirst(first string, keys []string) []string {
	out := []string{}
	if slices.Contains(keys, first) {
		out = append(out, first)
	}
	for _, key := range keys {
		if key != first {
			out = append(out, key)
		}
	}
	return out
}

var housingAIDraftDate = regexp.MustCompile(`(?:(?:[1-9]|1[0-2])月(?:初|中旬|底|(?:[1-9]|[12]\d|3[01])[号日])?|本月|下月|下个月|近期|随时|月底|月初)(?:可|可以|能|起|开始)?入住`)

func housingAIDraftParts(row M, request bool) M {
	parts := M{}
	place := S(row["city"]) + S(row["district"])
	if q := S(row["q"]); q != "" && housingAILine.FindString(q) == q {
		place += " " + q
	}
	if place = strings.TrimSpace(place); place != "" {
		parts["位置"] = place
	}
	if value := S(row["rent"]); value != "" {
		parts["租金"] = "月租 " + value + " 元"
	}
	if request {
		low, high := S(row["minRent"]), S(row["maxRent"])
		switch {
		case low != "" && high != "":
			parts["租金"] = "预算每月 " + low + " 至 " + high + " 元"
		case high != "":
			parts["租金"] = "预算每月不超过 " + high + " 元"
		case low != "":
			parts["租金"] = "预算每月 " + low + " 元起"
		}
		if t := S(row["maxMinutes"]); t != "" {
			parts["通勤"] = "希望单程通勤在 " + t + " 分钟内"
		}
	}
	facts := []string{}
	if kind := S(row["kind"]); kind != "" && kind != "不限" && kind != "转租" {
		facts = append(facts, kind)
	}
	if label := housingAIRoomLabel(row); label != "" {
		facts = append(facts, label)
	}
	if area := S(row["area"]); area != "" {
		facts = append(facts, area+"㎡")
	}
	if area := S(row["minArea"]); area != "" {
		facts = append(facts, "至少 "+area+"㎡")
	}
	if len(facts) > 0 {
		parts["户型"] = strings.Join(facts, " ")
	}
	if values := Texts(row["tags"]); len(values) > 0 {
		parts["特点"] = strings.Join(values, "、")
	}
	if date := S(row["move"]); date != "" {
		parts["入住"] = date
	}
	return parts
}

func (sel housingAISelection) draft(in M) (housingAIPlan, error) {
	intent := S(in["intent"])
	if intent != "求租" && intent != "转租" {
		return housingAIPlan{}, E(400, "请选择求租或转租")
	}
	text, valid := in["text"].(string)
	if in["text"] != nil && !valid || utf8.RuneCountInString(text) > 3000 || strings.TrimSpace(text) == "" && len(sel.rows) == 0 {
		return housingAIPlan{}, E(400, "请在 3000 字以内说明需求，或选择真实房源")
	}
	request := intent == "求租"
	f := housingAIParse(text, request)
	if date := housingAIDraftDate.FindString(housingAICleanText(text)); date != "" && date != "随时入住" {
		f.put("move", date, date)
	}
	parts := housingAIDraftParts(f.data, request)
	categories := []string{"位置", "租金", "户型", "特点", "入住", "通勤"}
	selected := []M{}
	// Never advertise two different rents, areas or locations as if they
	// described the same transfer. Requests may cite multiple reference homes.
	if !request && len(sel.rows) == 1 {
		merged := Clone(sel.rows[0])
		for key, value := range f.data {
			if key == "kind" && S(value) == "转租" {
				continue
			}
			if key == "tags" {
				tags := Texts(merged[key])
				for _, tag := range Texts(value) {
					if !slices.Contains(tags, tag) {
						tags = append(tags, tag)
					}
				}
				merged[key] = tags
				continue
			}
			if key != "layout" && merged[key] != nil && strings.TrimSuffix(S(merged[key]), "市") != strings.TrimSuffix(S(value), "市") {
				return housingAIPlan{}, E(409, "转租描述与所选房源有冲突，请核对位置、租金和户型后再试")
			}
			merged[key] = value
		}
		parts = housingAIDraftParts(merged, false)
	} else {
		for _, row := range sel.rows {
			p := housingAIDraftParts(row, false)
			if len(p) > 0 {
				selected = append(selected, p)
			}
		}
	}
	if len(parts) == 0 && len(selected) == 0 {
		return housingAIPlan{}, E(400, "请提供可用于文案的城市、户型、预算或入住条件，联系方式和具体地址将被略去")
	}
	available := []string{}
	for _, key := range categories {
		if parts[key] != nil || len(selected) > 0 && selected[0][key] != nil {
			available = append(available, key)
		}
	}
	render := func(tone, focus string) M {
		order := housingAIFirst(focus, categories)
		join := func(p M, n int) string {
			values := []string{}
			for _, k := range order {
				if v := S(p[k]); v != "" {
					values = append(values, v)
					if len(values) == n {
						break
					}
				}
			}
			return strings.Join(values, "，")
		}
		titleParts := parts
		if len(titleParts) == 0 {
			titleParts = selected[0]
		}
		title := "【" + intent + "】" + Clean(join(titleParts, 2), 66)
		greetings := map[string]string{"亲切": "大家好，想找一套合适的房子。", "正式": "现求租住房，意向条件如下。", "简明": "求租住房。"}
		closing := "如有匹配的房源，请通过平台私信说明租金、押付方式和可看房时间，谢谢。"
		if !request {
			greetings = map[string]string{"亲切": "大家好，有住房拟转租，欢迎了解。", "正式": "拟办理住房转租，以下信息供初步了解。", "简明": "住房拟转租。"}
			closing = "欢迎通过平台私信约看。转租以出租人同意及正式书面约定为准。"
		}
		lines := []string{greetings[tone]}
		if len(parts) > 0 {
			lines = append(lines, join(parts, len(categories))+"。")
		}
		if len(selected) > 0 {
			if request {
				lines = append(lines, "以下是我参考的房源条件。")
			}
			for i, p := range selected {
				prefix := ""
				if len(selected) > 1 {
					prefix = fmt.Sprintf("第%d套 · ", i+1)
				}
				lines = append(lines, prefix+join(p, len(categories))+"。")
			}
		}
		lines = append(lines, closing)
		return M{"title": title, "text": strings.Join(lines, "\n"), "warning": "请先核对房源、费用与发布权限。文案尚未保存或发布。"}
	}
	plan := housingAIPlan{local: render("亲切", "位置"), revisions: sel.revisions,
		input:       M{"文案用途": intent, "需求片段": housingAIFragments(f), "参考房源": sel.remoteRows(false)},
		instruction: "为用户撰写租房文案做两道单选题。第一题，语气选亲切、简明或正式。第二题，文案重点选" + strings.Join(available, "、") + "中的一个。只回答两个词，用逗号分隔，例如「亲切，" + available[0] + "」。"}
	plan.apply = func(raw string) M {
		reply := housingAIObject(raw)
		tone, focus := S(reply["tone"]), S(reply["focus"])
		if reply == nil {
			words := strings.FieldsFunc(raw, func(c rune) bool { return strings.ContainsRune("，,、\n ；;。", c) })
			if len(words) != 2 {
				return nil
			}
			tone, focus = words[0], words[1]
		}
		if !slices.Contains([]string{"亲切", "正式", "简明"}, tone) || !slices.Contains(available, focus) {
			return nil
		}
		return render(tone, focus)
	}
	return plan, nil
}

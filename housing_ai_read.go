package main

import (
	"slices"
	"strconv"
	"strings"
)

var housingAILabels = []struct{ key, label string }{
	{"city", "城市"}, {"district", "区县"}, {"q", "地铁线路"},
	{"minRent", "月租下限"}, {"maxRent", "月租上限"}, {"rent", "月租"},
	{"minArea", "最小面积"}, {"area", "面积"}, {"rooms", "居室数"}, {"layout", "户型"},
	{"kind", "出租方式"}, {"maxMinutes", "单程通勤上限"}, {"tags", "特点"},
}

func housingAIKnownCity(city string) bool {
	name := strings.TrimSuffix(city, "市")
	return name != "" && housingAICity.FindString(name) == name
}

// Only bounded administrative names are used in local prose. Search keywords,
// unrecognized place names and district names stay on the device.
func housingAIDistrictOK(name string) bool {
	return housingAIDistrictName.MatchString(name) && !housingAIUnsafeName.MatchString(name)
}
func housingAIFragments(f housingAIFacts) M {
	result := M{}
	for _, field := range housingAILabels {
		value, ok := f.data[field.key]
		if !ok {
			continue
		}
		switch field.key {
		case "q":
			if housingAILine.FindString(S(value)) != S(value) {
				continue
			}
		case "city":
			if !housingAIKnownCity(S(value)) {
				continue
			}
		case "district":
			continue
		}
		result[field.key] = f.proof[field.key]
	}
	return result
}

func housingAIListingPreview(f housingAIFacts) M {
	row := Clone(f.data)
	title := []string{}
	if place := S(row["city"]) + S(row["district"]); place != "" {
		title = append(title, place)
	}
	for _, k := range []string{"kind", "layout"} {
		if value := S(row[k]); value != "" {
			title = append(title, value)
		}
	}
	if num := S(row["area"]); num != "" {
		title = append(title, num+"㎡")
	}
	if rent := S(row["rent"]); rent != "" {
		title = append(title, rent+" 元/月")
	}
	if len(title) == 0 {
		title = append(title, "待核对的房源")
	}
	row["title"] = strings.Join(title, " · ")
	row["description"] = strings.Join(Texts(row["tags"]), "、")
	return row
}

func housingAIReadPlan(in M) (housingAIPlan, error) {
	filters := S(in["type"]) == "ai.filters"
	maxLen, field, outKey := 10000, "原帖", "listing"
	if filters {
		maxLen, field, outKey = 2000, "找房要求", "filters"
	}
	_, err := Field(in["text"], field, maxLen)
	if err != nil {
		return housingAIPlan{}, err
	}
	f := housingAIParse(strings.TrimSpace(in["text"].(string)), filters)
	if !filters && len(f.data) == 0 {
		return housingAIPlan{}, E(400, "没有找到可核验的房源字段，请补充原帖中的月租、户型或面积")
	}
	output := func(data M) M {
		result := M{outKey: data, "evidence": f.proof}
		if !filters {
			preview := f
			preview.data = data
			result[outKey] = housingAIListingPreview(preview)
		}
		if len(f.conflict) > 0 {
			keys := []string{}
			for _, field := range housingAILabels {
				if f.conflict[field.key] {
					keys = append(keys, field.label)
				}
			}
			result["warning"] = "以下信息存在多个取值，已留空，请核对原文中的" + strings.Join(keys, "、")
		}
		return result
	}
	plan := housingAIPlan{local: output(f.data)}
	fragments := housingAIFragments(f)
	if len(fragments) == 0 {
		return plan, nil
	}
	plan.input = M{outKey: fragments}
	plan.instruction = "核对房源原帖片段，把户型中的 rooms 转为房间数。"
	if filters {
		plan.instruction = "将找房条件转换为可搜索的筛选项。rooms 只填房间数。"
		if fragments["minRent"] != nil && fragments["maxRent"] != nil {
			plan.instruction += "租金范围中 minRent 是下限，maxRent 是上限。"
		}
	}
	plan.instruction += "保留全部原始字段名、文字及标签，金额按元/月，面积按平方米，时间按分钟，数值去掉单位并转成阿拉伯数字。只返回与输入相同结构的 JSON，不能增加新字段。"
	plan.apply = func(raw string) M {
		result := housingAIObject(raw)
		if result == nil {
			if strings.ContainsAny(raw, "{}[]") {
				return nil
			}
			// Plain Chinese responses go through exactly the same evidence check.
			result = housingAIParse(raw, filters).data
		} else if nested, present := result[outKey]; present {
			result = Obj(nested)
		}
		accepted := housingAIGroundedRead(result, f)
		if len(accepted) == 0 {
			return nil
		}
		return output(accepted)
	}
	return plan, nil
}

func housingAIGroundedRead(model M, f housingAIFacts) M {
	// Missing model fields never erase explicit local constraints. A model
	// may reorder tags or normalize a unit, but cannot add a new fact.
	checked := 0
	data := Clone(f.data)
	for key, value := range model {
		if value == nil || value == "" {
			continue
		}
		local, exists := data[key]
		if key == "tags" {
			if plain, ok := value.(string); ok {
				value = strings.FieldsFunc(plain, func(r rune) bool { return strings.ContainsRune("，,、 ", r) })
			}
			tags := Texts(value)
			if len(tags) != len(List(value)) {
				return nil
			}
			if len(tags) == 0 {
				switch value.(type) {
				case []string, []any:
					continue
				default:
					return nil
				}
			}
			if !exists {
				return nil
			}
			ordered := []string{}
			for _, tag := range tags {
				if !slices.Contains(Texts(local), tag) {
					original := slices.Index(Texts(f.proof[key]), tag)
					if original < 0 {
						return nil
					}
					tag = Texts(local)[original]
				}
				if !slices.Contains(ordered, tag) {
					ordered = append(ordered, tag)
				}
			}
			for _, tag := range Texts(local) {
				if !slices.Contains(ordered, tag) {
					ordered = append(ordered, tag)
				}
			}
			data[key] = ordered
		} else {
			if !exists {
				return nil
			}
			switch local.(type) {
			case float64, int:
				if !housingAIMeasureMatches(key, S(value), Num(local), S(f.proof[key])) {
					return nil
				}
			case string:
				if key == "city" {
					if strings.TrimSuffix(S(value), "市") != S(local) {
						return nil
					}
				} else if S(local) != S(value) {
					return nil
				}
			default:
				return nil
			}
		}
		checked++
	}
	if checked == 0 {
		return nil
	}
	return data
}

// Smaller chat models often keep units in otherwise well-formed results.
// Require a full measurement, a matching dimension and the identical value.
func housingAIMeasureMatches(key, raw string, want float64, proof string) bool {
	s := strings.TrimSpace(raw)
	if s == proof {
		return true
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n == want
	}
	var parts []string
	switch key {
	case "rent", "minRent", "maxRent":
		parts = housingAIRent.FindStringSubmatch(s)
	case "area", "minArea":
		parts = housingAIArea.FindStringSubmatch(s)
	case "rooms":
		parts = housingAIRooms.FindStringSubmatch(s)
	case "maxMinutes":
		if housingAITime.FindString(s) != s {
			return false
		}
		return Num(housingAIParse("通勤"+s, true).data[key]) == want
	}
	return len(parts) >= 2 && parts[0] == s && (len(parts) < 3 || parts[2] == "") && housingAIParseNumber(parts[1]) == want
}

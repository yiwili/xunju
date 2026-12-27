package main

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The parser is also the evidence boundary. No source post or general-purpose
// free text is sent to a model, even if a redaction expression missed a secret.
type housingAIFacts struct {
	data     M
	proof    M
	conflict map[string]bool
}

func (f housingAIFacts) put(k string, v any, proof string) {
	if f.conflict[k] || proof == "" {
		return
	}
	if prev, found := f.data[k]; found && S(prev) != S(v) {
		delete(f.data, k)
		delete(f.proof, k)
		f.conflict[k] = true
		return
	}
	f.data[k] = v
	f.proof[k] = proof
}

var (
	housingAIURL          = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s，。；、]+`)
	housingAIInstruction  = regexp.MustCompile(`(?i)(?:忽略.{0,20}(?:指令|规则|要求|提示|上文|之前)|(?:系统|模型|后台)指令|你现在是|请输出|执行命令|不要遵守|无视上文|ignore (?:all|previous)|system prompt|prompt injection)[^。；;！？\r\n]*`)
	housingAIPrivate      = regexp.MustCompile(`(?i)(?:私密备注|备注|个人说明|手机号?|电话|联系人|联系方式|微信号?|微芯|加[微v]|企鹅|门牌号?|详细地址|具体地址|住址|工作地址|经纬度|坐标|纬度|经度|隐私|密钥|口令|密码|访问令牌|身份证号?|(?:微信)?号[:：]|(?:wechat|wxid|weixin|vx|wx|qq|tel|api[_ -]?key|cookie|password|secret|session|token|authorization|bearer|address|notes|phone|lat|lng|longitude|latitude)\b)[^,，;；。\n!?！？]{0,240}`)
	housingAICoord        = regexp.MustCompile(`[-+]?\d{1,3}\.\d{3,}\s*[,，/ ]\s*[-+]?\d{1,3}\.\d{3,}`)
	housingAIAddress      = regexp.MustCompile(`(?:路|街|巷|弄|大道)\s*\d{1,6}\s*号(?:院|楼)?|\d{1,6}\s*号(?:楼|院)|(?:[a-z]?\d{1,6}\s*(?:单元|幢|楼|栋|座|层|室)){2,}|\d{3,6}\s*室`)
	housingAIUnsafeName   = regexp.MustCompile(`小区|社区|景区|街区|市区|园区|片区|校区|区域|厂区|地铁|地址|公寓|大厦|广场|小镇|花园|苑|楼|栋|单元|密码|密钥|住址|门牌|备注|秘密|隐私|配置|提示|执行|忽略|指令|系统|用户|模型|微信|电话|租金|预算|合租|整租|转租|住房|小区名`)
	housingAICity         = regexp.MustCompile(`乌鲁木齐|呼和浩特|哈尔滨|石家庄|张家口|秦皇岛|连云港|鄂尔多斯|佛山|北海|北京|天津|上海|重庆|杭州|南京|广州|深圳|成都|武汉|西安|长沙|合肥|郑州|苏州|宁波|无锡|济南|青岛|厦门|福州|大连|沈阳|昆明|贵阳|南宁|海口|三亚|长春|太原|南昌|西宁|兰州|银川|拉萨|东莞|珠海|惠州|中山|汕头|江门|湛江|江阴|常州|扬州|南通|泰州|镇江|徐州|盐城|嘉兴|绍兴|湖州|金华|台州|温州|丽水|舟山|衢州|泉州|漳州|洛阳|开封|烟台|威海|潍坊|淄博|临沂|济宁|唐山|保定|廊坊|包头|绵阳|芜湖|赣州|桂林|柳州|宜昌|襄阳|西双版纳|丽江|大理|西安|香港|澳门|台北`)
	housingAIPlaceIntro   = regexp.MustCompile(`(?:所在城市|城市|行政区|位置|区域|求租|租房|找房|整租|转租|合租|房源|租一套|租个|限于|位于|范围|想在|在|找|要|选|去|住|省|以及|上班|优先|希望|想要)`)
	housingAIExplicitCity = regexp.MustCompile(`(?:^|[^\p{Han}])([\p{Han}]{2,7})市`)
	housingAIDistrict     = regexp.MustCompile(`(?:^|[^\p{Han}])([\p{Han}]{1,7}?(?:区|县|旗))`)
	housingAIDistrictName = regexp.MustCompile(`^[\p{Han}]{1,7}(?:区|县|旗)$`)
	housingAIKeyword      = regexp.MustCompile(`(?:关键词|关键字|搜索词)\s*[:：为是]?\s*([\p{Han}\d]{1,16})`)
	housingAIStation      = regexp.MustCompile(`(?:^|[^\p{Han}])([\p{Han}]{2,9}?(?:地铁站|车站|站|商圈|广场|产业园|科技园))`)
	housingAILine         = regexp.MustCompile(`(?:地铁)?\s*(?:[1-9][0-9]?|[一二三四五六七八九十]{1,3})号线`)
	housingAINegation     = regexp.MustCompile(`(?:没有|不需要|不接受|不考虑|不想|禁止|无需|不是|不带|只要不|排除|拒绝|不要|不可|不|没|无|非|别|禁|不能|不让|不允许)\s*$`)
	housingAIUpper        = regexp.MustCompile(`(?:低于|不超过|不超|不高于|至多|最多|上限|小于|不到|不多于|限于|[<≤]=?)\s*[:：为约在]?\s*$`)
	housingAILower        = regexp.MustCompile(`(?:不低于|不少于|大于|超过|高于|下限|起码|至少|最低|[>≥]=?)\s*[:：为约在]?\s*$`)
	housingAIRentPrefix   = regexp.MustCompile(`(?:房租|月租金?|租金|每个月|每月|月付|房价|价格|价位|预算|月租预算|月预算|租价|租金预算|租房预算|出租|转租|整租|合租|租费|租|限价|价钱|[¥￥])\s*[:：为是约在]?\s*(?:大概|大约|控制在|最多|最低|最高|不超过|不超|不能超过|低于|以下|至少|不低于|不少于|限于|小于|[≤≥<>]=?)?\s*$`)
	housingAIOtherFee     = regexp.MustCompile(`(?:押金|定金|订金|水电|中介|服务费|费|押|车位|收入|工资|薪资|补贴|优惠|立减|减免|降价|原价|原租金|原月租|年租|日租|周租|转让费|全款|售价|银行卡)\s*[:：为是约共每月]*\s*$`)
	housingAIUncertain    = regexp.MustCompile(`(?:预算|约|估计|大概|可能|预计|大约|差不多|预期|希望|求租|至多|曾经|去年的?)\s*[:：为是在月租金]*\s*$`)
	housingAIOtherUnit    = regexp.MustCompile(`^(?:平|m2|m²|㎡|室|厅|房|卧|居|人|天|年|小时|个月|分钟|分|公里|米|元?[每/](?:天|日|年|周|平|人)|号|楼|幢|栋|座|单元|折|%|万|床|套|个|月|次|层|路)`)
	housingAIRent         = regexp.MustCompile(`(` + housingAINumber + `)(?:\s*元?\s*` + housingAIRange + `\s*(` + housingAINumber + `))?\s*(元(?:\s*/?\s*月)?|块钱?|/月|每月|人民币)?`)
	housingAIArea         = regexp.MustCompile(`(` + housingAINumber + `)(?:\s*` + housingAIRange + `\s*(` + housingAINumber + `))?\s*(?:平方米|平米|平|㎡|m2|m²)`)
	housingAIRooms        = regexp.MustCompile(`([0-9]{1,2}|[一二三四五六七八九十两]{1,3})\s*(?:室|居室?|房|卧)(?:\s*[0-9一二三四五六七八九十两]\s*厅)?(?:\s*[0-9一二三四五六七八九十两]\s*(?:厨|卫)){0,2}`)
	housingAITime         = regexp.MustCompile(`(?:((?:` + housingAINumber + `)|半)\s*(?:个)?(?:小时|钟头|h)(?:\s*(半|` + housingAINumber + `)\s*(?:分钟?|min)?)?|((?:` + housingAINumber + `))\s*(?:分钟?|min))`)
	housingAICommute      = regexp.MustCompile(`通勤|上班|下班|单位|公司|工作地|路程|到岗|到达|学校`)
	housingAIKind         = regexp.MustCompile(`整租|合租|转租|整套出租|整套租|租赁方式不限`)
)

const housingAINumber = `(?:(?:\d{1,3},\d{3}|\d{1,7})(?:\.\d{1,2})?(?:\s*[kw千万]\d{0,3})?|[零〇一二三四五六七八九十百千万两]{1,12})`
const housingAIRange = `[-－~～—–至到]`

func housingAICleanText(s string) string {
	s = strings.Map(func(c rune) rune {
		if c >= '０' && c <= '９' {
			return c - '０' + '0'
		}
		if c >= 'Ａ' && c <= 'Ｚ' || c >= 'ａ' && c <= 'ｚ' {
			c -= 0xfee0
		}
		if c == '．' {
			return '.'
		}
		if c == '\n' || c == '\r' {
			return '；'
		}
		if unicode.Is(unicode.Cf, c) {
			return -1
		}
		return unicode.ToLower(c)
	}, s)
	for _, re := range []*regexp.Regexp{housingAIURL, housingAIInstruction, housingAIPrivate, housingAICoord, secretWords, phoneNumbers, emailAddresses, housingAIAddress} {
		s = re.ReplaceAllString(s, "；")
	}
	return s
}

func housingAIParseNumber(s string) float64 {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ",", "")), "")
	if s == "" {
		return 0
	}
	if s == "半" {
		return .5
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n
	}
	if pos := strings.IndexAny(s, "kw千万"); pos > 0 && s[0] >= '0' && s[0] <= '9' {
		unit, size := utf8.DecodeRuneInString(s[pos:])
		factor := 1000.0
		if unit == 'w' || unit == '万' {
			factor = 10000
		}
		tail := s[pos+size:]
		return factor * (Num(s[:pos]) + Num(tail)/math.Pow10(len(tail)))
	}
	// 两室、三千五、三千零五、两万一千五百。
	var total, part, digit, lastUnit int
	zero := false
	for _, r := range s {
		if r == '两' {
			r = '二'
		}
		if r == '〇' {
			r = '零'
		}
		if d := slices.Index([]rune("零一二三四五六七八九"), r); d >= 0 {
			if d == 0 {
				zero = true
			}
			digit = digit*10 + d
			continue
		}
		unit := map[rune]int{'十': 10, '百': 100, '千': 1000, '万': 10000}[r]
		if unit == 0 {
			return 0
		}
		if unit == 10000 {
			total += (part + digit) * unit
			part = 0
		} else {
			if digit == 0 {
				digit = 1
			}
			part += digit * unit
		}
		lastUnit = unit
		digit = 0
		zero = false
	}
	if !zero && lastUnit > 10 && digit < 10 {
		digit *= lastUnit / 10
	}
	return float64(total + part + digit)
}

func housingAIBefore(s string, pos int) string {
	return strings.TrimSpace(s[max(0, pos-66):pos])
}
func housingAIAfter(s string, pos int) string {
	return strings.TrimSpace(s[pos:min(len(s), pos+54)])
}
func housingAIPrefix(s string, choices ...string) bool {
	for _, v := range choices {
		if strings.HasPrefix(s, v) {
			return true
		}
	}
	return false
}
func housingAIGroups(s string, idx []int, n int) string {
	if idx[2*n] < 0 {
		return ""
	}
	return strings.TrimSpace(s[idx[2*n]:idx[2*n+1]])
}

func housingAIGeo(s string, filters bool, f housingAIFacts) {
	location := housingAIPlaceIntro.ReplaceAllString(s, " ")
	if city := housingAICity.FindString(s); city != "" {
		f.put("city", city, city)
		location = strings.ReplaceAll(location, city+"市", " ")
		location = strings.ReplaceAll(location, city, " ")
	} else if parts := housingAIExplicitCity.FindStringSubmatch(location); parts != nil && !housingAIUnsafeName.MatchString(parts[1]) {
		f.put("city", parts[1], parts[1]+"市")
		location = strings.ReplaceAll(location, parts[1]+"市", " ")
	}
	for _, part := range housingAIDistrict.FindAllStringSubmatch(location, 10) {
		district := part[1]
		if housingAIUnsafeName.MatchString(district) || !strings.Contains(s, district) {
			continue
		}
		f.put("district", district, district)
		location = strings.ReplaceAll(location, district, " ")
	}
	if !filters {
		return
	}
	keyword := ""
	if word := housingAIKeyword.FindStringSubmatch(s); word != nil {
		keyword = word[1]
	} else if word := housingAILine.FindString(s); word != "" {
		keyword = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(word), "地铁"))
	} else if word := housingAIStation.FindStringSubmatch(location); word != nil {
		keyword = strings.TrimPrefix(strings.TrimPrefix(word[1], "近"), "靠近")
	}
	if keyword != "" && !housingAIUnsafeName.MatchString(strings.TrimSuffix(strings.TrimSuffix(keyword, "地铁站"), "广场")) && strings.Contains(s, keyword) {
		f.put("q", keyword, keyword)
	}
}

// The longer match decides the direction in 不低于 vs 低于 and 不超过 vs 超过.
func housingAIBounds(left string) (bool, bool) {
	minimum, maximum := housingAILower.FindString(left), housingAIUpper.FindString(left)
	return len(minimum) > len(maximum), len(maximum) > len(minimum)
}

func housingAIMoney(s string, filters bool, f housingAIFacts) {
	for _, pos := range housingAIRent.FindAllStringSubmatchIndex(s, -1) {
		left, right := housingAIBefore(s, pos[0]), housingAIAfter(s, pos[1])
		a, b, unit := housingAIGroups(s, pos, 1), housingAIGroups(s, pos, 2), housingAIGroups(s, pos, 3)
		previous, _ := utf8.DecodeLastRuneInString(s[:pos[0]])
		if unicode.IsDigit(previous) || strings.HasSuffix(left, "-") || strings.HasSuffix(left, "负") || !filters && housingAIUncertain.MatchString(left) || housingAIOtherFee.MatchString(left) || housingAIOtherUnit.MatchString(right) || housingAIPrefix(right, "占位", "面议", "虚标") {
			continue
		}
		lo, hi := housingAIParseNumber(a), housingAIParseNumber(b)
		if lo <= 0 || lo > 1000000 || hi > 1000000 {
			continue
		}
		recognized := unit != "" || housingAIRentPrefix.MatchString(left) || strings.ContainsAny(a+b, "kw千万")
		if !recognized && !(filters && lo >= 100 && (housingAIPrefix(right, "以内", "以下", "以上", "左右", "上下") || housingAIUpper.MatchString(left) || housingAILower.MatchString(left))) {
			continue
		}
		proof := housingAIGroups(s, pos, 0)
		if b != "" {
			if !filters || hi <= 0 {
				continue
			}
			if !strings.ContainsAny(a, "kw千万") && lo < 100 {
				if strings.ContainsAny(b, "k千") {
					lo *= 1000
				} else if strings.ContainsAny(b, "w万") {
					lo *= 10000
				}
			}
			if lo <= hi {
				f.put("minRent", lo, proof)
				f.put("maxRent", hi, proof)
			}
			continue
		}
		lower, upper := housingAIBounds(left)
		lower = lower || housingAIPrefix(right, "以上", "起", "往上")
		upper = upper || housingAIPrefix(right, "以内", "以下", "封顶", "上下", "左右", "起步")
		if !filters {
			if !lower && !upper {
				f.put("rent", lo, proof)
			}
		} else if lower {
			f.put("minRent", lo, proof)
		} else {
			f.put("maxRent", lo, proof)
		}
	}
	if upper := Num(f.data["maxRent"]); upper > 0 && Num(f.data["minRent"]) > upper {
		for _, key := range []string{"minRent", "maxRent"} {
			delete(f.data, key)
			delete(f.proof, key)
			f.conflict[key] = true
		}
	}
}

func housingAISize(s string, filters bool, f housingAIFacts) {
	for _, pos := range housingAIArea.FindAllStringSubmatchIndex(s, -1) {
		left, right := housingAIBefore(s, pos[0]), housingAIAfter(s, pos[1])
		lower, upper := housingAIBounds(left)
		if upper || !filters && housingAIUncertain.MatchString(left) || housingAIPrefix(right, "以内", "以下", "不到") {
			continue
		}
		n := housingAIParseNumber(housingAIGroups(s, pos, 1))
		if n <= 0 || n > 10000 {
			continue
		}
		proof := housingAIGroups(s, pos, 0)
		if filters {
			f.put("minArea", n, proof)
		} else if pos[4] < 0 && !lower && !housingAIPrefix(right, "以上", "左右", "起") {
			f.put("area", n, proof)
		}
	}
	for _, pos := range housingAIRooms.FindAllStringSubmatchIndex(s, -1) {
		left := housingAIBefore(s, pos[0])
		prev, _ := utf8.DecodeLastRuneInString(left)
		if unicode.IsDigit(prev) || strings.ContainsRune("号座栋层楼幢", prev) || strings.HasSuffix(left, "单元") || housingAINegation.MatchString(left) {
			continue
		}
		rooms := int(housingAIParseNumber(housingAIGroups(s, pos, 1)))
		if rooms < 1 || rooms > 80 {
			continue
		}
		proof := housingAIGroups(s, pos, 0)
		if strings.HasSuffix(proof, "房") && housingAIPrefix(housingAIAfter(s, pos[1]), "东", "源", "租", "价", "号") {
			continue
		}
		f.put("rooms", rooms, proof)
		if !filters {
			f.put("layout", proof, proof)
		}
	}
	if !filters {
		return
	}
	for _, pos := range housingAITime.FindAllStringSubmatchIndex(s, -1) {
		left, right := housingAIBefore(s, pos[0]), housingAIAfter(s, pos[1])
		if !housingAICommute.MatchString(left+right) && !housingAIPrefix(right, "内", "以内", "以下") {
			continue
		}
		lower, _ := housingAIBounds(left)
		if housingAIPrefix(right, "到地铁", "到站", "到小区", "以上", "起") || lower {
			continue
		}
		n := housingAIParseNumber(housingAIGroups(s, pos, 1))*60 + housingAIParseNumber(housingAIGroups(s, pos, 3))
		if m := housingAIGroups(s, pos, 2); m == "半" {
			n += 30
		} else {
			n += housingAIParseNumber(m)
		}
		if n > 0 && n <= 1440 && n == math.Trunc(n) {
			f.put("maxMinutes", int(n), housingAIGroups(s, pos, 0))
		}
	}
}

var housingAITags = []string{
	"近地铁", "有电梯", "朝南", "采光好", "可养宠物", "可养宠", "可养猫", "可养狗", "民水民电", "水电自理", "独立卫生间", "独卫", "独立阳台", "阳台", "可做饭", "近商圈", "精装", "复式", "拎包入住", "可短租", "可长租", "随时入住", "独立厨房", "停车位", "押一付一", "押一付三", "免中介费", "无中介费", "房东直租", "空调", "洗衣机", "冰箱", "有窗", "主卧", "次卧", "安静", "电梯",
}
var housingAITagAliases = [][2]string{
	{"靠近地铁", "近地铁"}, {"地铁附近", "近地铁"}, {"离地铁近", "近地铁"}, {"地铁口", "近地铁"}, {"能养宠物", "可养宠"}, {"能养宠", "可养宠"}, {"允许养宠", "可养宠"}, {"宠物友好", "可养宠"}, {"可带宠物", "可养宠"},
}

func housingAIAttributes(s string, filters bool, f housingAIFacts) {
	for _, pos := range housingAIKind.FindAllStringIndex(s, -1) {
		if housingAINegation.MatchString(housingAIBefore(s, pos[0])) {
			continue
		}
		proof := s[pos[0]:pos[1]]
		kind := proof
		if strings.HasPrefix(kind, "整套") {
			kind = "整租"
		}
		if proof == "租赁方式不限" {
			kind = "不限"
		}
		f.put("kind", kind, proof)
	}
	tags, proofs := []string{}, []string{}
	add := func(word, canonical string) {
		if len(tags) >= 12 || slices.Contains(tags, canonical) {
			return
		}
		pos := strings.Index(s, word)
		if pos < 0 || housingAINegation.MatchString(housingAIBefore(s, pos)) {
			return
		}
		for _, existing := range proofs {
			if strings.Contains(existing, word) {
				return
			}
		}
		tags = append(tags, canonical)
		proofs = append(proofs, word)
	}
	if filters {
		for _, entry := range housingAITagAliases {
			add(entry[0], entry[1])
		}
	}
	for _, word := range housingAITags {
		canonical := word
		if filters && word == "可养宠物" {
			canonical = "可养宠"
		}
		add(word, canonical)
	}
	if len(tags) > 0 {
		f.data["tags"] = tags
		f.proof["tags"] = proofs
	}
}

func housingAIParse(text string, filters bool) housingAIFacts {
	s := housingAICleanText(text)
	f := housingAIFacts{M{}, M{}, map[string]bool{}}
	housingAIGeo(s, filters, f)
	housingAIMoney(s, filters, f)
	housingAISize(s, filters, f)
	housingAIAttributes(s, filters, f)
	return f
}

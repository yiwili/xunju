package main

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
)

type sampleHome struct {
	photo, title, district, areaName, kind, layout, tags string
	rent, area, rooms                                    int
	lat, lng                                             float64
}

func (h *Housing) ensureExamples() error {
	const version = "sample-1"
	if h.DB.Raw("seed", version) != nil {
		return nil
	}
	examples := []sampleHome{
		{"18470967", "黄龙 · 朝南一居，客厅带阳台", "西湖区", "黄龙体育中心附近", "整租", "1室1厅", "近地铁,朝南,有电梯", 3680, 49, 1, 30.2712, 120.1289},
		{"19650953", "凤起路 · 砖墙暖调两居", "拱墅区", "凤起路站附近", "整租", "2室1厅", "近地铁,可养宠,采光好", 4650, 67, 2, 30.2631, 120.1666},
		{"19889112", "滨江 · 挑高复式两居", "滨江区", "江陵路站附近", "转租", "2室2厅", "近地铁,有电梯,复式", 4290, 76, 2, 30.2056, 120.2101},
		{"8092165", "翠苑 · 采光主卧，随时入住", "西湖区", "翠苑生活区", "合租", "3室1厅", "可短租,朝南,独立阳台", 1950, 24, 3, 30.2893, 120.1211},
		{"4208390", "钱江新城 · 餐客厅一体两居", "上城区", "市民中心附近", "整租", "2室2厅", "有电梯,可做饭,近地铁", 5520, 88, 2, 30.2437, 120.2165},
		{"6186821", "武林广场 · 近商圈精装一居", "拱墅区", "武林广场附近", "整租", "1室1厅", "近地铁,有电梯,精装", 3850, 48, 1, 30.2773, 120.1621},
		{"7031735", "文三路 · 独立卧室与客厅", "西湖区", "文三路沿线", "转租", "1室1厅", "朝南,可短租,采光好", 3150, 42, 1, 30.2777, 120.1014},
		{"6312353", "近江 · 河边安静次卧", "上城区", "近江站附近", "合租", "2室1厅", "近地铁,拎包入住,有电梯", 2260, 21, 2, 30.2205, 120.1875},
	}
	now := Ms()
	return h.DB.Atomic(func(s *Store) error {
		for i, x := range examples {
			id := fmt.Sprintf("example-%02d", i+1)
			ts := now - int64(i+1)*3600000
			p := M{"name": x.areaName, "lat": x.lat, "lng": x.lng, "crs": "wgs84", "cityCode": "0571"}
			row := M{"id": id, "demo": true, "source": "demo", "title": x.title, "city": "杭州", "district": x.district, "address": x.areaName,
				"point": p, "rent": x.rent, "area": x.area, "rooms": x.rooms, "layout": x.layout, "kind": x.kind, "tags": sanitizeTags(x.tags),
				"description": "这是虚构的体验房源，位置、价格、户型和通勤仅供试用。室内照片为独立示意素材，与真实地址无关。",
				"media":       []M{{"kind": "image", "url": "/photos/" + x.photo + ".jpg", "caption": "示例室内照片 · Pexels"}},
				"favorite":    false, "stage": "待看", "updated": ts, "created": ts, "published": ts, "revision": ID()}
			if err := writeHouse(s, row, "sample:"+id); err != nil {
				return err
			}
		}
		s.Put("seed", version, true)
		return nil
	})
}

type searchSpec struct {
	where                string
	args                 []any
	order                string
	sort                 string
	radius               float64
	commute, limit, page int
}

func filters(in M) (searchSpec, error) {
	f := searchSpec{where: "demo=?", args: []any{bit(B(in["demo"]))}, limit: Int(in["limit"]), page: max(1, min(100000, Int(in["page"]))), sort: S(in["sort"])}
	if f.limit <= 0 {
		f.limit = 24
	}
	f.limit = min(f.limit, 60)
	add := func(clause string, param ...any) { f.where += " AND " + clause; f.args = append(f.args, param...) }
	if B(in["favorite"]) || B(in["favorites"]) {
		add("favorite=1")
	}
	if x := Clean(in["stage"], 16); housingStages[x] {
		add("stage=?", x)
	} else if x != "全部" {
		add("stage<>'已排除'")
	}
	for _, k := range []string{"city", "district"} {
		if x := Clean(in[k], 48); x != "" {
			if k == "city" {
				x = strings.TrimSuffix(x, "市")
				add("city IN (?,?)", x, x+"市")
			} else {
				add("instr(district,?)>0", x)
			}
		}
	}
	if x := S(in["kind"]); housingKinds[x] && x != "不限" {
		add("kind=?", x)
	}
	if B(in["located"]) {
		add("lat IS NOT NULL")
	}
	if a := Texts(in["sources"]); len(a) > 0 {
		args := []any{}
		for _, v := range a {
			if sourceLabel.MatchString(v) && len(args) < 28 {
				args = append(args, v)
			}
		}
		if len(args) == 0 {
			return f, E(400, "请选择有效来源")
		}
		add("source IN (?"+strings.Repeat(",?", len(args)-1)+")", args...)
	}
	for _, arg := range []struct {
		k, clause string
		limit     float64
	}{
		{"minRent", "rent>=?", 1000000}, {"maxRent", "rent>0 AND rent<=?", 1000000}, {"minArea", "area>=?", 10000}, {"maxArea", "area>0 AND area<=?", 10000}, {"rooms", "rooms=?", 80},
		{"maxMinutes", "", 1440}, {"radius", "", 20000},
	} {
		val, err := typedNumber(in[arg.k], arg.limit, arg.k == "rooms" || arg.k == "maxMinutes")
		if err != nil {
			return f, err
		}
		if val == 0 {
			continue
		}
		if arg.k == "radius" {
			f.radius = val
		} else if arg.k == "maxMinutes" {
			f.commute = int(val)
		} else {
			add(arg.clause, val)
		}
	}
	if Num(in["maxRent"]) > 0 && Num(in["minRent"]) > Num(in["maxRent"]) || Num(in["maxArea"]) > 0 && Num(in["minArea"]) > Num(in["maxArea"]) {
		return f, E(400, "下限不能大于上限")
	}
	words := strings.Fields(keyText(Clean(in["q"], 160)))
	if len(words) > 16 {
		return f, E(400, "请将搜索词缩短到 16 个以内")
	}
	for _, word := range append(words, sanitizeTags(in["tags"])...) {
		add("instr(keywords,?)>0", keyText(word))
	}
	switch f.sort {
	case "rent":
		f.order = "(rent=0),rent,"
	case "priceDesc":
		f.order = "rent DESC,"
	case "area":
		f.order = "area DESC,"
	}
	f.order += "updated DESC,id"
	return f, nil
}

func (h *Housing) Search(in M) (M, error) {
	f, err := filters(in)
	if err != nil {
		return nil, err
	}
	t := h.tripSettings(B(in["demo"]))
	offset := (f.page - 1) * f.limit
	var hits int
	out := []M{}
	byGeo := f.commute > 0 || f.radius > 0 || f.sort == "commute" || f.sort == "distance"
	if byGeo && Obj(t["point"]) == nil {
		return nil, E(400, "请先设置通勤目的地")
	}
	// Keep the count and the page on one snapshot, even when a feed is updating.
	err = h.DB.Atomic(func(s *Store) error {
		if !byGeo {
			mustDB(s.q.QueryRow("SELECT count(*) FROM homes WHERE "+f.where, f.args...).Scan(&hits))
			out = s.rows("SELECT body FROM homes WHERE "+f.where+" ORDER BY "+f.order+" LIMIT ? OFFSET ?", append(f.args, f.limit, offset)...)
			return nil
		}
		// Sorting by commute needs only coordinates. Decode full JSON for one page.
		type rank struct {
			id    string
			value float64
		}
		values := []rank{}
		rows, err := s.q.Query("SELECT id,lat,lng,crs FROM homes WHERE "+f.where+" ORDER BY "+f.order, f.args...)
		mustDB(err)
		defer rows.Close()
		for rows.Next() {
			var id string
			var lat, lng sql.NullFloat64
			var crs sql.NullString
			mustDB(rows.Scan(&id, &lat, &lng, &crs))
			var trip M
			if lat.Valid && lng.Valid {
				trip = h.trip(M{"lat": lat.Float64, "lng": lng.Float64, "crs": crs.String}, t)
			}
			if trip == nil && (f.commute > 0 || f.radius > 0) {
				continue
			}
			if f.commute > 0 && Int(trip["minutes"]) > f.commute || f.radius > 0 && Num(trip["straight"]) > f.radius {
				continue
			}
			value := math.Inf(1)
			if trip != nil {
				value = Num(trip["minutes"])
				if f.sort == "distance" {
					value = Num(trip["straight"])
				}
			}
			values = append(values, rank{id, value})
		}
		mustDB(rows.Err())
		mustDB(rows.Close())
		if f.sort == "distance" || f.sort == "commute" {
			sort.SliceStable(values, func(i, j int) bool { return values[i].value < values[j].value })
		}
		hits = len(values)
		for _, x := range values[min(offset, hits):min(offset+f.limit, hits)] {
			row, _ := readHouse(s, false, x.id)
			out = append(out, row)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, item := range out {
		h.attachTrip(item, t)
	}
	return M{"items": out, "total": hits, "limit": f.limit, "page": f.page, "trip": t}, nil
}

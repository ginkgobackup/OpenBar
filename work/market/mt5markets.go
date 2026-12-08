package market

import (
	"strings"
	"time"
)

// MT5Market is a market an MT5 terminal's broker usually lists: its code,
// what it is, what it is priced in and the smallest step it trades at. The
// terminal's own SymbolInfo has the last word on the step, and its
// Description on what it is; these are for before it is asked, and for the
// day lines and the 4-hour bars.
type MT5Market struct {
	Code, Name string
	English    string // what it is in English, for a search in English: "gold"
	Tick       float64
	Pair       bool // a currency pair: its day begins at midnight London's
	Index      bool
	Venue      string
}

// MT5Markets are the markets the terminals' brokers most often list: the
// ones a broker's demo account opens with, which is what a chart of them
// needs before the terminal is asked anything.
//
// The others are still there, named MT5:whatever-the-terminal-calls-it, and
// read off SymbolInfo: only the day lines of a market not listed here fall
// back to the settings' own.
var MT5Markets = func() []MT5Market {
	var out []MT5Market
	gold := func(code, name, english string, tick float64) {
		out = append(out, MT5Market{Code: code, Name: name, English: english, Tick: tick, Venue: "贵金属"})
	}
	fx := func(code, name, english string, tick float64) {
		out = append(out, MT5Market{Code: code, Name: name, English: english, Tick: tick, Pair: true, Venue: "外汇"})
	}
	idx := func(code, name, english string, tick float64) {
		out = append(out, MT5Market{Code: code, Name: name, English: english, Tick: tick, Index: true, Venue: "指数"})
	}
	// Metals
	gold("XAUUSD", "黄金/美元", "gold spot", 0.01)
	gold("XAGUSD", "白银/美元", "silver spot", 0.001)
	gold("XAUEUR", "黄金/欧元", "gold in euro", 0.01)
	gold("XPTUSD", "铂金/美元", "platinum spot", 0.01)
	gold("XPDUSD", "钯金/美元", "palladium spot", 0.01)
	// Majors and the crosses brokers carry
	fx("EURUSD", "欧元/美元", "euro dollar", 0.00001)
	fx("GBPUSD", "英镑/美元", "pound cable", 0.00001)
	fx("USDJPY", "美元/日元", "dollar yen", 0.001)
	fx("USDCHF", "美元/瑞郎", "dollar franc", 0.00001)
	fx("USDCAD", "美元/加元", "dollar canadian", 0.00001)
	fx("AUDUSD", "澳元/美元", "aussie dollar", 0.00001)
	fx("NZDUSD", "纽元/美元", "kiwi dollar", 0.00001)
	fx("EURGBP", "欧元/英镑", "euro pound", 0.00001)
	fx("EURJPY", "欧元/日元", "euro yen", 0.001)
	fx("GBPJPY", "英镑/日元", "pound yen", 0.001)
	fx("AUDJPY", "澳元/日元", "aussie yen", 0.001)
	fx("EURAUD", "欧元/澳元", "euro aussie", 0.00001)
	fx("EURCHF", "欧元/瑞郎", "euro franc", 0.00001)
	fx("EURNZD", "欧元/纽元", "euro kiwi", 0.00001)
	fx("GBPCHF", "英镑/瑞郎", "pound franc", 0.00001)
	fx("GBPAUD", "英镑/澳元", "pound aussie", 0.00001)
	fx("GBPCAD", "英镑/加元", "pound canadian", 0.00001)
	fx("AUDCAD", "澳元/加元", "aussie canadian", 0.00001)
	fx("AUDCHF", "澳元/瑞郎", "aussie franc", 0.00001)
	fx("AUDNZD", "澳元/纽元", "aussie kiwi", 0.00001)
	fx("CADJPY", "加元/日元", "canadian yen", 0.001)
	fx("CHFJPY", "瑞郎/日元", "franc yen", 0.001)
	fx("NZDJPY", "纽元/日元", "kiwi yen", 0.001)
	fx("USDCNH", "美元/离岸人民币", "dollar offshore yuan", 0.00001)
	fx("USDMXN", "美元/墨西哥比索", "dollar mexican peso", 0.00001)
	fx("USDZAR", "美元/南非兰特", "dollar south african rand", 0.00001)
	fx("USDTRY", "美元/土耳其里拉", "dollar turkish lira", 0.00001)
	fx("USDSGD", "美元/新加坡元", "dollar singapore", 0.00001)
	fx("USDHKD", "美元/港币", "dollar hong kong", 0.00001)
	// Stock indices, as CFDs
	idx("US30", "道琼斯工业指数", "dow jones", 0.1)
	idx("NAS100", "纳斯达克100指数", "nasdaq", 0.1)
	idx("SPX500", "标普500指数", "s p 500", 0.1)
	idx("US2000", "罗素2000指数", "russell 2000", 0.01)
	idx("GER40", "德国DAX40指数", "dax germany", 0.1)
	idx("UK100", "英国富时100指数", "ftse london", 0.1)
	idx("FRA40", "法国CAC40指数", "cac france", 0.1)
	idx("EU50", "欧洲斯托克50指数", "euro stoxx", 0.01)
	idx("JP225", "日经225指数", "nikkei japan", 1)
	idx("HK50", "恒生指数", "hang seng hong kong", 1)
	idx("AUS200", "澳洲ASX200指数", "asx australia", 0.1)
	idx("CHINA50", "富时中国A50指数", "china a50", 0.1)
	// Energy and metals as CFDs
	gold("USOIL", "WTI原油", "wti oil crude", 0.01)
	gold("UKOIL", "布伦特原油", "brent oil crude", 0.01)
	gold("NGAS", "天然气", "natural gas", 0.001)
	gold("COPPER", "铜", "copper", 0.0001)
	// Crypto, where the broker's CFD differs from the exchange's spot
	gold("BTCUSD", "比特币", "bitcoin", 0.01)
	gold("ETHUSD", "以太坊", "ethereum", 0.01)
	return out
}()

// mt5MarketOf is the market an MT5 code is of, on its own, false where the
// terminal is to be asked: a broker's code may carry a suffix ("XAUUSD.a")
// or be one of its own.
// MT5Name is what a market of a terminal's is called in English: a market
// MT5Markets knows by an English word, else its code, which a broker's own
// names always are ("US500.a"). The Chinese names above stay for a chart's
// title and the search; an English panel reads this instead, so it does not
// show a broker's own Chinese description as if it were one of its words.
func MT5Name(code string) string {
	for _, m := range MT5Markets {
		if equalFoldASCII(m.Code, code) {
			return m.English
		}
	}
	return code
}

// mt5MarketOf is the market a code names, as MT5Markets lists it.
func mt5MarketOf(code string) (Instrument, bool) {
	for _, m := range MT5Markets {
		if !equalFoldASCII(m.Code, code) {
			continue
		}
		in := Instrument{ID: MT5Prefix + m.Code, Code: m.Code, Name: m.Name, Ticker: m.Code, Tick: m.Tick, Venue: m.Venue}
		in.Loc = mt5Loc(m)
		in.Opens = mt5Opens(m)
		return in, true
	}
	return Instrument{ID: MT5Prefix + code, Code: code, Ticker: code, Venue: "MT5"}, false
}

// mt5Loc and mt5Opens are when a market's day begins where it trades: a
// currency pair at midnight London's, an index at its exchange's open, a
// metal or energy at New York's evening, as the CFDs follow the futures.
func mt5Loc(m MT5Market) *time.Location {
	switch {
	case m.Pair:
		return london
	case m.Index:
		switch m.Code {
		case "GER40", "FRA40", "EU50", "UK100":
			return berlin
		case "JP225":
			return tokyo
		case "HK50", "CHINA50":
			return hongKong
		case "AUS200":
			return sydney
		}
		return newYork
	}
	return newYork
}

func mt5Opens(m MT5Market) time.Duration {
	if m.Pair {
		return 0
	}
	if m.Index {
		return hm(9, 30)
	}
	return hm(18, 0)
}

// equalFoldASCII compares two ASCII identifiers, as a broker's codes are.
func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'a' <= x && x <= 'z' {
			x -= 'a' - 'A'
		}
		if 'a' <= y && y <= 'z' {
			y -= 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// MT5Search finds the markets of a query: by their codes and by what they
// are ("gold" in Chinese or English, "nas", "eurusd"). The watchlist's
// heading finds them all, "mt5" as "metatrader": what a click on the heading
// of the search's MT5 section is.
//
// listed are the markets the terminal's broker has beyond the ones every
// broker of these carries: its Hong Kong stocks, its gold in grams. They are
// found by their codes and by what the terminal calls them, and they come
// after the known ones, a broker's 453 of them otherwise burying the gold
// the search was for.
func MT5Search(q string, listed ...MT5Symbol) []Instrument {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return nil
	}
	code := strings.ToUpper(strings.TrimPrefix(strings.ToUpper(q), "MT5:"))
	whole := strings.HasPrefix("mt5", q) || strings.HasPrefix("metatrader", q) ||
		strings.HasPrefix("metatrader5", q) || strings.HasPrefix("mt5:", q) || strings.HasPrefix("meta", q)
	var out []Instrument
	seen := map[string]bool{}
	add := func(in Instrument) {
		if in.ID == "" || seen[in.ID] {
			return
		}
		seen[in.ID] = true
		out = append(out, in)
	}
	for _, m := range MT5Markets {
		in, _ := mt5MarketOf(strings.ToUpper(m.Code))
		if whole || strings.Contains(strings.ToLower(m.Code), q) || strings.EqualFold(m.Name, q) ||
			strings.Contains(strings.ToLower(m.Name), q) || strings.Contains(strings.ToLower(m.English), q) ||
			equalFoldASCII(m.Code, code) {
			add(in)
		}
	}
	// A broker's own markets are found by their names and codes, not by
	// "mt5": the heading lists the markets every broker of these carries, a
	// few hundred of a broker's own burying them.
	if whole {
		return out
	}
	for _, s := range listed {
		if !strings.Contains(strings.ToLower(s.Code), q) && !strings.Contains(strings.ToLower(s.Desc), q) &&
			!equalFoldASCII(s.Code, code) && !equalFoldASCII(s.Code, q) {
			continue
		}
		add(mt5Listed(s))
	}
	return out
}

// mt5Listed is a market the terminal lists, as the terminal names it: one
// MT5Markets knows by its code, or a market of the broker's own, whose day
// begins as its group's kind of market does.
func mt5Listed(s MT5Symbol) Instrument {
	code := strings.ToUpper(s.Code)
	if in, ok := mt5MarketOf(code); ok {
		return in
	}
	in := Instrument{ID: MT5Prefix + code, Code: code, Ticker: code, Name: s.Desc, Venue: mt5Group(s.Group)}
	switch in.Venue {
	case "外汇", "交叉外汇":
		in.FX, in.Loc, in.Opens = true, london, 0
	case "港股":
		in.Loc, in.Opens = hongKong, hm(9, 30)
	case "美股":
		in.Loc, in.Opens = newYork, hm(9, 30)
	case "指数":
		in.Index = true
	case "贵金属", "能源":
		in.Loc, in.Opens = newYork, 18*time.Hour
	}
	return in
}

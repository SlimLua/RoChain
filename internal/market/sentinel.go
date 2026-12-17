package market

import (
	"context"
	"github.com/jackc/pgx/v5"
	"sort"
)

type Sale struct {
	ID                       string
	Seller, Buyer, Price, At int64
	Linked, Flagged          bool
}
type Candle struct{ Start, Open, High, Low, Close, Units, Turnover int64 }
type Signal struct{ Sale, Reason string }
type Report struct {
	Candles         []Candle
	Volume, Trusted int
	Concentration   float64
	Reference       *float64
	Spread          *int64
	Confidence      string
	Signals         []Signal
}

func median(v []int64) float64 {
	a := append([]int64(nil), v...)
	sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
	n := len(a)
	return float64(a[(n-1)/2]+a[n/2]) / 2
}

// Analyze receives completed sales ordered by time and durable sequence.
func Analyze(rows []Sale, seconds int64) Report {
	if seconds != 60 && seconds != 3600 && seconds != 86400 {
		seconds = 3600
	}
	r := Report{Volume: len(rows), Confidence: "sparse"}
	party := map[int64]int{}
	edges := map[[2]int64]int{}
	clean := []int64{}
	buyers := map[int64]bool{}
	sellers := map[int64]bool{}
	for _, s := range rows {
		party[s.Seller]++
		party[s.Buyer]++
	}
	for _, n := range party {
		if share := float64(n) / float64(len(rows)*2); share > r.Concentration {
			r.Concentration = share
		}
	}
	for _, s := range rows {
		bad := false
		flag := func(code string) { bad = true; r.Signals = append(r.Signals, Signal{s.ID, code}) }
		a, b := s.Seller, s.Buyer
		if s.Linked || a == b {
			flag("LINKED")
		}
		if s.Flagged {
			flag("REVIEW")
		}
		edges[[2]int64{a, b}]++
		if edges[[2]int64{a, b}] >= 3 && edges[[2]int64{b, a}] == 0 {
			flag("ONE_WAY")
		}
		cycle := edges[[2]int64{b, a}] > 0
		if !cycle {
			for pair := range edges {
				if pair[0] == b && edges[[2]int64{pair[1], a}] > 0 {
					cycle = true
					break
				}
			}
		}
		if cycle {
			flag("CYCLE")
		}
		if len(rows) >= 8 && (party[a]*5 > len(rows)*4 || party[b]*5 > len(rows)*4) {
			flag("CONCENTRATED")
		}
		if len(clean) >= 8 {
			m := median(clean)
			if float64(s.Price) > 3*m || float64(s.Price)*3 < m {
				flag("EXTREME")
			}
		}
		if bad {
			continue
		}
		clean = append(clean, s.Price)
		buyers[b] = true
		sellers[a] = true
		start := s.At / seconds * seconds
		if len(r.Candles) == 0 || r.Candles[len(r.Candles)-1].Start != start {
			r.Candles = append(r.Candles, Candle{Start: start, Open: s.Price, High: s.Price, Low: s.Price})
		}
		c := &r.Candles[len(r.Candles)-1]
		c.High = max(c.High, s.Price)
		c.Low = min(c.Low, s.Price)
		c.Close = s.Price
		c.Units++
		c.Turnover += s.Price
	}
	r.Trusted = len(clean)
	if len(clean) >= 8 && len(buyers) >= 4 && len(sellers) >= 4 && r.Concentration <= .4 {
		m := median(clean)
		r.Reference = &m
		r.Confidence = "sampled"
	}
	return r
}
func Insights(ctx context.Context, tx pgx.Tx, e, def, trait string, seconds int64) (Report, error) {
	rows, err := tx.Query(ctx, `SELECT s.sale,s.actor_id,b.actor_id,s.amount,extract(epoch from s.at_time)::bigint,
 coalesce(x.link_group=y.link_group,false),coalesce(x.flagged OR y.flagged,false)
 FROM market_activity s JOIN market_activity b USING(economy_id,sale)
 JOIN asset_instances i ON i.economy_id=s.economy_id AND i.instance_id=s.instance_id
 LEFT JOIN market_members x ON x.economy_id=s.economy_id AND x.actor_id=s.actor_id
 LEFT JOIN market_members y ON y.economy_id=b.economy_id AND y.actor_id=b.actor_id
 WHERE s.economy_id=$1 AND i.definition_id=$2 AND 'v'||i.definition_version::text=$3
 AND s.direction='sold' AND b.direction='bought' AND s.at_time>now()-interval '30 days'
 ORDER BY s.at_time DESC,s.seq DESC LIMIT 500`, e, def, trait)
	if err != nil {
		return Report{}, err
	}
	sales, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Sale])
	if err != nil {
		return Report{}, err
	}
	for i, j := 0, len(sales)-1; i < j; i, j = i+1, j-1 {
		sales[i], sales[j] = sales[j], sales[i]
	}
	r := Analyze(sales, seconds)
	err = tx.QueryRow(ctx, `SELECT min(price) FILTER(WHERE side='ask')-max(price) FILTER(WHERE side='bid') FROM market_orders
 WHERE economy_id=$1 AND definition_id=$2 AND trait=$3 AND state='active' AND expires>now()`, e, def, trait).Scan(&r.Spread)
	return r, err
}

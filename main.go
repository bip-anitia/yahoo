package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"

	yfa "github.com/oscarli916/yahoo-finance-api"
)

type Row struct {
	Date  string  `json:"date"`
	ETF   float64 `json:"etf"`
	Bench float64 `json:"bench"`
	Delta float64 `json:"delta"`
}

const (
	etfSymbol   = "URTH"
	benchSymbol = "ACWI"
)

func getHistory(symbol string) (map[string]yfa.PriceData, error) {
	ticker := yfa.NewTicker(symbol)
	return ticker.History(yfa.HistoryQuery{Range: "max", Interval: "1mo"})
}

func buildSeries() ([]Row, error) {
	etfData, err := getHistory(etfSymbol)
	if err != nil {
		return nil, err
	}
	if len(etfData) == 0 {
		return nil, fmt.Errorf("no data for %s", etfSymbol)
	}

	benchData, err := getHistory(benchSymbol)
	if err != nil {
		return nil, err
	}
	if len(benchData) == 0 {
		return nil, fmt.Errorf("no data for %s", benchSymbol)
	}

	keysETF := make([]string, 0, len(etfData))
	for k := range etfData {
		keysETF = append(keysETF, k)
	}
	sort.Strings(keysETF)

	benchSet := map[string]bool{}
	for k := range benchData {
		benchSet[k] = true
	}

	commonKeys := make([]string, 0, len(keysETF))
	for _, k := range keysETF {
		if benchSet[k] {
			commonKeys = append(commonKeys, k)
		}
	}
	sort.Strings(commonKeys)
	if len(commonKeys) == 0 {
		return nil, fmt.Errorf("no common months between series")
	}

	first := commonKeys[0]
	baseETF := etfData[first].Close
	baseBench := benchData[first].Close

	rows := make([]Row, 0, len(commonKeys))
	for _, k := range commonKeys {
		closeETF := etfData[k].Close
		closeBench := benchData[k].Close
		idxETF := 100 * closeETF / baseETF
		idxBench := 100 * closeBench / baseBench
		rows = append(rows, Row{
			Date:  k,
			ETF:   idxETF,
			Bench: idxBench,
			Delta: idxETF - idxBench,
		})
	}

	return rows, nil
}

func writeCSV(w http.ResponseWriter) error {
	rows, err := buildSeries()
	if err != nil {
		return err
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Date", "Index_ETF_100", "Index_Bench_100"})
	for _, row := range rows {
		_ = cw.Write([]string{
			row.Date,
			fmt.Sprintf("%.6f", row.ETF),
			fmt.Sprintf("%.6f", row.Bench),
		})
	}
	cw.Flush()
	return cw.Error()
}

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		rows, err := buildSeries()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		rowsJSON, err := json.Marshal(rows)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		fmt.Fprint(w, `<!doctype html>
<html lang="it">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>Confronto ETF vs Benchmark</title>
  <style>
    :root{
      --bg:#f4f6fb;
      --card:#ffffff;
      --ink:#0f172a;
      --muted:#556070;
      --grid:#e7ebf2;
      --etf:#1b6ef3;
      --bench:#f59f00;
      --pos:#2fb344;
      --neg:#e8590c;
    }
    body{
      font-family:"Space Grotesk","Segoe UI",sans-serif;
      margin:24px;
      background:linear-gradient(180deg,#f7f9ff 0%,#f2f4fb 100%);
      color:var(--ink);
    }
    h1{margin:0 0 6px;font-size:28px;letter-spacing:-0.02em}
    .sub{font-size:13px;color:var(--muted)}
    .card{
      background:var(--card);
      border:1px solid #e6e9f0;
      border-radius:12px;
      padding:16px 18px;
      margin:12px 0;
      box-shadow:0 6px 16px rgba(15,23,42,0.06);
    }
    table{border-collapse:collapse;width:100%;font-size:12px}
    th,td{border-bottom:1px solid #edf0f6;padding:8px 10px;text-align:right}
    th:first-child,td:first-child{text-align:left}
    .row{display:flex;gap:16px;flex-wrap:wrap}
    canvas{width:100%;height:320px;border:1px solid #eef1f6;border-radius:10px;background:#fff}
    .legend{font-size:12px;color:var(--muted)}
    .legend .dot{display:inline-block;width:10px;height:10px;border-radius:50%;margin-right:6px;vertical-align:middle}
    .stats{display:flex;gap:16px;flex-wrap:wrap;margin-top:8px}
    .stat{min-width:160px}
    .stat .label{font-size:11px;color:var(--muted);text-transform:uppercase;letter-spacing:0.08em}
    .stat .value{font-size:18px;font-weight:600}
    .controls{display:flex;align-items:center;gap:12px;flex-wrap:wrap}
    select{padding:6px 8px;border-radius:6px;border:1px solid #d8deea}
    a.btn{
      text-decoration:none;
      color:#fff;
      background:#111827;
      padding:6px 10px;
      border-radius:8px;
      font-size:12px;
    }
  </style>
 </head>
<body>
`)
		fmt.Fprintf(w, "<h1>%s vs %s</h1>\n", etfSymbol, benchSymbol)
		fmt.Fprint(w, `  <div class="sub">Indice base 100 e differenza mensile (ETF - Benchmark)</div>
  <div class="legend">
    <span class="dot" style="background:var(--etf)"></span>ETF
    <span class="dot" style="background:var(--bench);margin-left:12px"></span>Benchmark
    <span class="dot" style="background:var(--pos);margin-left:12px"></span>Delta positivo
    <span class="dot" style="background:var(--neg);margin-left:12px"></span>Delta negativo
  </div>
  <div id="status" class="legend"></div>
  <div class="stats">
    <div class="stat"><div class="label">Ultimo mese</div><div id="lastDate" class="value">-</div></div>
    <div class="stat"><div class="label">ETF (base 100)</div><div id="lastETF" class="value">-</div></div>
    <div class="stat"><div class="label">Benchmark (base 100)</div><div id="lastBench" class="value">-</div></div>
    <div class="stat"><div class="label">Delta</div><div id="lastDelta" class="value">-</div></div>
  </div>
  <div class="row">
    <div class="card" style="flex:1 1 480px">
      <canvas id="lineChart" width="900" height="320"></canvas>
    </div>
  </div>
  <div class="row">
    <div class="card" style="flex:1 1 480px">
      <canvas id="barChart" width="900" height="320"></canvas>
    </div>
  </div>
  <div class="card controls">
    <label for="range">Periodo:</label>
    <select id="range">
      <option value="all">Tutto</option>
      <option value="60">Ultimi 60 mesi</option>
      <option value="36">Ultimi 36 mesi</option>
      <option value="24">Ultimi 24 mesi</option>
    </select>
    <a class="btn" href="/comparison.csv">Scarica CSV</a>
  </div>
  <div class="card">
    <table id="dataTable">
      <thead>
        <tr>
          <th>Data</th>
          <th>ETF (base 100)</th>
          <th>Benchmark (base 100)</th>
          <th>Delta</th>
        </tr>
      </thead>
      <tbody></tbody>
    </table>
  </div>
<script>
const rawData = `)
		fmt.Fprint(w, string(rowsJSON))
		fmt.Fprint(w, `;
document.getElementById('status').textContent = 'Righe caricate: ' + rawData.length;
function fmtDate(d){ return d.slice(2,7); }
function getCss(name){ return getComputedStyle(document.documentElement).getPropertyValue(name).trim(); }

function getFilteredData(){
  const sel = document.getElementById('range').value;
  if (sel === 'all') return rawData;
  const n = parseInt(sel, 10);
  return rawData.slice(-n);
}

function render(){
  const data = getFilteredData();
  if (!data.length) {
    const tbody = document.querySelector('#dataTable tbody');
    tbody.innerHTML = '<tr><td colspan="4">Nessun dato disponibile</td></tr>';
    drawLines([]);
    drawBars([]);
    return;
  }
  const tbody = document.querySelector('#dataTable tbody');
  tbody.innerHTML = '';
  data.forEach(d=>{
    const tr = document.createElement('tr');
    tr.innerHTML = '<td>'+d.date+'</td><td>'+d.etf.toFixed(3)+'</td><td>'+d.bench.toFixed(3)+'</td><td>'+d.delta.toFixed(3)+'</td>';
    tbody.appendChild(tr);
  });

  const last = data[data.length-1];
  document.getElementById('lastDate').textContent = last.date;
  document.getElementById('lastETF').textContent = last.etf.toFixed(2);
  document.getElementById('lastBench').textContent = last.bench.toFixed(2);
  document.getElementById('lastDelta').textContent = last.delta.toFixed(2);

  drawLines(data);
  drawBars(data);
}

function drawBars(data){
  const canvas = document.getElementById('barChart');
  const ctx = canvas.getContext('2d');
  const w = canvas.width, h = canvas.height;
  ctx.clearRect(0,0,w,h);

  const padding = 40;
  const innerW = w - padding*2;
  const innerH = h - padding*2;

  const deltas = data.map(d=>d.delta);
  const maxAbs = Math.max(...deltas.map(d=>Math.abs(d))) || 1;
  const ticks = 4;

  // axes
  ctx.strokeStyle = '#cbd5e1';
  ctx.beginPath();
  ctx.moveTo(padding, h/2);
  ctx.lineTo(w-padding, h/2);
  ctx.stroke();

  // y-axis tick labels
  ctx.fillStyle = '#6b7280';
  ctx.font = '11px sans-serif';
  for (let i = 0; i <= ticks; i++) {
    const val = maxAbs - (maxAbs / ticks) * i;
    const y = padding + (innerH/2) * (i / ticks);
    ctx.fillText(val.toFixed(2), 6, y + 4);
  }
  for (let i = 1; i <= ticks; i++) {
    const val = - (maxAbs / ticks) * i;
    const y = h/2 + (innerH/2) * (i / ticks);
    ctx.fillText(val.toFixed(2), 6, y + 4);
  }

  const barW = innerW / data.length;
  data.forEach((d,i)=>{
    const x = padding + i*barW;
    const barH = (Math.abs(d.delta)/maxAbs) * (innerH/2);
    const y = d.delta >=0 ? h/2 - barH : h/2;
    ctx.fillStyle = d.delta >=0 ? getCss('--pos') : getCss('--neg');
    ctx.fillRect(x, y, Math.max(1, barW-1), barH);
  });

  ctx.fillStyle = '#6b7280';
  ctx.fillText('Delta (ETF - Benchmark)', padding, padding-10);
}

function drawLines(data){
  const canvas = document.getElementById('lineChart');
  const ctx = canvas.getContext('2d');
  const w = canvas.width, h = canvas.height;
  ctx.clearRect(0,0,w,h);
  const padding = 40;
  const innerW = w - padding*2;
  const innerH = h - padding*2;
  const values = data.flatMap(d=>[d.etf, d.bench]);
  const minV = Math.min(...values);
  const maxV = Math.max(...values);
  const ticks = 4;
  const scaleX = i => padding + (i/(data.length-1 || 1)) * innerW;
  const scaleY = v => padding + (1 - (v - minV)/(maxV - minV || 1)) * innerH;

  // gridlines
  ctx.strokeStyle = '#eef1f6';
  for (let i = 0; i <= 4; i++) {
    const y = padding + (innerH/4)*i;
    ctx.beginPath();
    ctx.moveTo(padding, y);
    ctx.lineTo(w-padding, y);
    ctx.stroke();
  }

  // y-axis tick labels
  ctx.fillStyle = '#6b7280';
  ctx.font = '11px sans-serif';
  for (let i = 0; i <= ticks; i++) {
    const val = maxV - (maxV - minV) * (i / ticks);
    const y = padding + (innerH) * (i / ticks);
    ctx.fillText(val.toFixed(1), 6, y + 4);
  }

  // underperformance bands (delta < 0)
  ctx.fillStyle = 'rgba(232,89,12,0.08)';
  const bandW = innerW / data.length;
  data.forEach((d,i)=>{
    if (d.delta >= 0) return;
    const x = padding + i*bandW;
    ctx.fillRect(x, padding, Math.max(1, bandW-1), innerH);
  });

  // axes
  ctx.strokeStyle = '#cbd5e1';
  ctx.beginPath();
  ctx.moveTo(padding, padding);
  ctx.lineTo(padding, h-padding);
  ctx.lineTo(w-padding, h-padding);
  ctx.stroke();

  // ETF line
  ctx.strokeStyle = getCss('--etf');
  ctx.beginPath();
  data.forEach((d,i)=>{
    const x = scaleX(i);
    const y = scaleY(d.etf);
    if(i===0) ctx.moveTo(x,y); else ctx.lineTo(x,y);
  });
  ctx.stroke();

  // Bench line
  ctx.strokeStyle = getCss('--bench');
  ctx.beginPath();
  data.forEach((d,i)=>{
    const x = scaleX(i);
    const y = scaleY(d.bench);
    if(i===0) ctx.moveTo(x,y); else ctx.lineTo(x,y);
  });
  ctx.stroke();

  // x-axis labels at regular intervals
  const step = Math.max(1, Math.ceil(data.length / 10));
  ctx.fillStyle = '#6b7280';
  ctx.font = '11px sans-serif';
  data.forEach((d,i)=>{
    if (i % step !== 0 && i !== data.length - 1) return;
    const x = scaleX(i);
    ctx.save();
    ctx.translate(x - 10, h - 6);
    ctx.rotate(-0.35);
    ctx.fillText(fmtDate(d.date), 0, 0);
    ctx.restore();
  });

  ctx.fillStyle = '#6b7280';
  ctx.fillText('Indice base 100', padding, padding-10);
}

// Simple tooltip for bars
const barCanvas = document.getElementById('barChart');
const tooltip = document.createElement('div');
tooltip.style.position = 'fixed';
tooltip.style.padding = '6px 8px';
tooltip.style.background = '#222';
tooltip.style.color = '#fff';
tooltip.style.fontSize = '12px';
tooltip.style.borderRadius = '4px';
tooltip.style.pointerEvents = 'none';
tooltip.style.display = 'none';
document.body.appendChild(tooltip);

barCanvas.addEventListener('mousemove', (e)=>{
  const data = getFilteredData();
  if(!data.length) return;
  const rect = barCanvas.getBoundingClientRect();
  const x = e.clientX - rect.left;
  const padding = 40;
  const innerW = barCanvas.width - padding*2;
  const barW = innerW / data.length;
  const idx = Math.floor((x - padding)/barW);
  if(idx < 0 || idx >= data.length){ tooltip.style.display='none'; return; }
  const d = data[idx];
  tooltip.textContent = d.date + ' | ETF ' + d.etf.toFixed(2) + ' | Bench ' + d.bench.toFixed(2) + ' | Delta ' + d.delta.toFixed(2);
  tooltip.style.left = (e.clientX + 10) + 'px';
  tooltip.style.top = (e.clientY + 10) + 'px';
  tooltip.style.display = 'block';
});
barCanvas.addEventListener('mouseleave', ()=>{ tooltip.style.display='none'; });

document.getElementById('range').addEventListener('change', render);
render();
</script>
</body>
</html>`)
	})

	http.HandleFunc("/comparison.csv", func(w http.ResponseWriter, r *http.Request) {
		if err := writeCSV(w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	addr := ":8080"
	log.Printf("Serving CSV at http://localhost%s/comparison.csv", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// Minimal canvas sparkline renderer. Deliberately hand-rolled instead of
// vendoring a charting library: the dashboard only needs a handful of
// small trend lines, not zoom/pan/tooltip interactivity.

// The ring around the newest-point dot, in px beyond the dot's radius.
const SPARK_DOT_RING = 3;

// sparkStyle reads the sparkline drawing properties of the active theme and
// returns { shape, lineWidth, fill, fillAlpha, dot, dotSize, grid, cardBg, border }.
// `canvas` is the sparkline's canvas, whose computed value the fill alpha is
// read from.
function sparkStyle(canvas) {
  return {
    shape: themeKeyword('--spark-shape', ['line', 'step']),
    lineWidth: themeNumber('--spark-line-width', 0.5, 6),
    fill: themeKeyword('--spark-fill', ['fade', 'flat']),
    fillAlpha: themeNumber('--spark-fill-alpha', 0, 1, canvas),
    dot: themeKeyword('--spark-dot', ['ring', 'none']),
    dotSize: themeNumber('--spark-dot-size', 2, 16),
    grid: themeKeyword('--spark-grid', ['none', 'lines']),
    cardBg: themeColor('--card-bg'),
    border: themeColor('--border'),
  };
}

// drawSparkGrid draws the baseline and the two dashed grid lines in `color`.
function drawSparkGrid(ctx, width, height, color) {
  ctx.save();
  ctx.strokeStyle = color;
  ctx.lineWidth = 1;
  ctx.lineCap = 'butt';
  ctx.setLineDash([]);
  ctx.beginPath();
  ctx.moveTo(0, height - 0.5);
  ctx.lineTo(width, height - 0.5);
  ctx.stroke();
  ctx.setLineDash([2, 4]);
  [0.25, 0.625].forEach(f => {
    const y = Math.round(height * f) + 0.5;
    ctx.beginPath();
    ctx.moveTo(0, y);
    ctx.lineTo(width, y);
    ctx.stroke();
  });
  ctx.setLineDash([]);
  ctx.restore();
}

// traceSparkline adds the path through the points xy ({ x, y }) to ctx, held
// horizontally to the next x when `stepped`.
function traceSparkline(ctx, xy, stepped) {
  ctx.beginPath();
  xy.forEach((p, i) => {
    if (i === 0) {
      ctx.moveTo(p.x, p.y);
      return;
    }
    if (stepped) {
      ctx.lineTo(p.x, xy[i - 1].y);
    }
    ctx.lineTo(p.x, p.y);
  });
}

// fillSparkline fills the area under the line through xy in `color` as
// `style` (see sparkStyle) says: flat at the fill alpha, or faded to
// transparent towards the bottom. The gradient erases the fill
// (destination-out) from none at the top to all of it at the bottom, so any
// CSS colour works.
function fillSparkline(ctx, xy, height, color, style) {
  const first = xy[0];
  const last = xy[xy.length - 1];
  traceSparkline(ctx, xy, style.shape === 'step');
  ctx.lineTo(last.x, height);
  ctx.lineTo(first.x, height);
  ctx.closePath();
  ctx.save();
  ctx.clip();
  ctx.globalAlpha = style.fillAlpha;
  ctx.fillStyle = color;
  ctx.fill();
  // A 'flat' fill (any word but 'fade') keeps the fill alpha alone.
  if (style.fill === 'fade') {
    ctx.globalAlpha = 1;
    const fade = ctx.createLinearGradient(0, 0, 0, height);
    fade.addColorStop(0, 'rgba(0, 0, 0, 0)');
    fade.addColorStop(1, 'rgba(0, 0, 0, 1)');
    ctx.globalCompositeOperation = 'destination-out';
    ctx.fillStyle = fade;
    ctx.fillRect(first.x, 0, last.x - first.x, height);
    ctx.globalCompositeOperation = 'source-over';
  }
  ctx.restore();
}

// drawSparkDot draws the newest-point dot at `last` ({ x, y }) with a ring in
// the card colour; `style` is the result of sparkStyle. The dot's diameter is
// style.dotSize, the ring is SPARK_DOT_RING px wider all around.
function drawSparkDot(ctx, last, color, style) {
  ctx.beginPath();
  ctx.arc(last.x, last.y, style.dotSize / 2 + SPARK_DOT_RING, 0, 2 * Math.PI);
  ctx.fillStyle = style.cardBg;
  ctx.fill();
  ctx.beginPath();
  ctx.arc(last.x, last.y, style.dotSize / 2, 0, 2 * Math.PI);
  ctx.fillStyle = color;
  ctx.fill();
}

// valueRange returns { lo, hi }, the smallest and the largest of the numbers
// values in one pass, without spreading them into an argument list (a series
// may hold up to 1,000,000 points); { lo: Infinity, hi: -Infinity } for none.
function valueRange(values) {
  let lo = Infinity;
  let hi = -Infinity;
  for (const v of values) {
    if (v < lo) lo = v;
    if (v > hi) hi = v;
  }
  return { lo, hi };
}

function drawSparkline(canvas, points, opts) {
  opts = opts || {};
  const color = opts.color || themeColor('--accent', canvas);
  const dpr = window.devicePixelRatio || 1;
  const cssWidth = canvas.clientWidth || 260;
  const cssHeight = canvas.clientHeight || 48;

  canvas.width = cssWidth * dpr;
  canvas.height = cssHeight * dpr;

  const ctx = canvas.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, cssWidth, cssHeight);

  if (!points || points.length < 2) {
    return;
  }

  const values = points.map(p => p.v);
  const range = valueRange(values);
  let min = opts.min !== undefined ? opts.min : range.lo;
  let max = opts.max !== undefined ? opts.max : range.hi;
  if (max - min < 1e-9) {
    // Flat line: pad the range so it renders as a straight line at
    // mid-height instead of collapsing to zero height.
    min -= 1;
    max += 1;
  }

  // The plot is inset far enough that the newest-point dot (its radius plus
  // the 3 px ring) stays inside the canvas at the right, top and bottom edges.
  const style = sparkStyle(canvas);
  const pad = style.dotSize / 2 + SPARK_DOT_RING;
  const stepX = (cssWidth - pad * 2) / (points.length - 1);

  const yFor = v => {
    const t = (v - min) / (max - min);
    return cssHeight - pad - t * (cssHeight - pad * 2);
  };

  const xy = points.map((p, i) => ({ x: pad + i * stepX, y: yFor(p.v) }));

  if (style.grid !== 'none') {
    drawSparkGrid(ctx, cssWidth, cssHeight, style.border);
  }
  fillSparkline(ctx, xy, cssHeight, color, style);

  traceSparkline(ctx, xy, style.shape === 'step');
  ctx.strokeStyle = color;
  ctx.lineWidth = style.lineWidth;
  ctx.lineJoin = 'round';
  ctx.lineCap = 'round';
  ctx.stroke();

  if (style.dot !== 'none') {
    drawSparkDot(ctx, xy[xy.length - 1], color, style);
  }
}

// Time-scaled line chart for series whose points are not evenly spaced
// (drawSparkline spaces them by index). lines is [{ points: [{ t, v }], color }]
// with t in milliseconds; opts is { from, to, gapMs, markers, markerColor } in
// milliseconds. The y scale runs from 0 to the largest value, a line is broken
// where neighboring points are more than gapMs apart, and each marker is a
// dashed vertical line.
function drawTimeChart(canvas, lines, opts) {
  const dpr = window.devicePixelRatio || 1;
  const cssWidth = canvas.clientWidth || 260;
  const cssHeight = canvas.clientHeight || 64;

  canvas.width = cssWidth * dpr;
  canvas.height = cssHeight * dpr;

  const ctx = canvas.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, cssWidth, cssHeight);

  const values = [];
  lines.forEach(line => line.points.forEach(p => values.push(p.v)));
  if (!values.length) {
    return;
  }
  const yMin = 0;
  let yMax = valueRange(values).hi;
  if (yMax - yMin < 1e-9) {
    yMax = yMin + 1;
  }

  const pad = 3;
  const span = opts.to - opts.from || 1;
  const xFor = t => pad + ((t - opts.from) / span) * (cssWidth - pad * 2);
  const yFor = v => cssHeight - pad - ((v - yMin) / (yMax - yMin)) * (cssHeight - pad * 2);

  ctx.lineWidth = 1;
  ctx.strokeStyle = opts.markerColor;
  ctx.setLineDash([3, 3]);
  (opts.markers || []).forEach(t => {
    const x = Math.round(xFor(t)) + 0.5;
    ctx.beginPath();
    ctx.moveTo(x, 0);
    ctx.lineTo(x, cssHeight);
    ctx.stroke();
  });
  ctx.setLineDash([]);

  ctx.lineWidth = 1.5;
  lines.forEach(line => {
    ctx.beginPath();
    let prev = null;
    line.points.forEach(p => {
      const x = xFor(p.t);
      const y = yFor(p.v);
      if (prev === null || p.t - prev.t > opts.gapMs) {
        ctx.moveTo(x, y);
      } else {
        ctx.lineTo(x, y);
      }
      prev = p;
    });
    ctx.strokeStyle = line.color;
    ctx.stroke();
  });
}

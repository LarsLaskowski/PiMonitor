// Minimal canvas half-circle gauge for load-average values. Scale runs
// from 0 to `max` (typically the CPU core count, since a load average
// above the core count indicates an overloaded system) and is colored
// via the same ok/warn/crit thresholds used elsewhere in the dashboard.
//
// Canvas angles are measured clockwise from the positive x-axis (0 =
// right, PI/2 = down, PI = left, 3*PI/2 = up). The visible gauge arc runs
// over the top of the circle, i.e. clockwise from PI (left) to 2*PI
// (right) passing through 3*PI/2 (up) - so `anticlockwise` must be false.
function gaugeColorVar(colorClass) {
  if (colorClass === 'metric-crit') return '--crit';
  if (colorClass === 'metric-warn') return '--warn';
  return '--ok-fill';
}

// drawGaugeRing draws the ring gauge: a full-circle track and, from 12 o'clock
// clockwise, the value arc over `fraction` (0 to 1) of a full turn. `ring` is
// { width, height, lineWidth, lineCap, trackColor, fillColor }. The ring is
// centred and its outer edge, caps included, touches the smaller canvas side.
// Nothing is drawn for a fraction of 0, so round caps leave no dot.
function drawGaugeRing(ctx, ring, fraction) {
  const cx = ring.width / 2;
  const cy = ring.height / 2;
  const radius = Math.max(1, Math.min(ring.width, ring.height) / 2 - ring.lineWidth / 2);

  ctx.beginPath();
  ctx.arc(cx, cy, radius, 0, 2 * Math.PI);
  ctx.lineWidth = ring.lineWidth;
  ctx.strokeStyle = ring.trackColor;
  ctx.stroke();

  if (fraction <= 0) return;
  ctx.beginPath();
  ctx.arc(cx, cy, radius, -Math.PI / 2, -Math.PI / 2 + 2 * Math.PI * fraction, false);
  ctx.lineWidth = ring.lineWidth;
  ctx.strokeStyle = ring.fillColor;
  ctx.lineCap = ring.lineCap;
  ctx.stroke();
}

function drawGauge(canvas, value, max, colorClass) {
  const dpr = window.devicePixelRatio || 1;
  const cssWidth = canvas.clientWidth || 80;
  const cssHeight = canvas.clientHeight || 70;

  canvas.width = cssWidth * dpr;
  canvas.height = cssHeight * dpr;

  const ctx = canvas.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, cssWidth, cssHeight);

  const lineWidth = themeNumber('--gauge-width', 1, 12);
  const lineCap = themeKeyword('--gauge-cap', ['round', 'butt']);
  const shape = themeKeyword('--gauge-shape', ['half', 'ring']);
  const trackColor = themeColor('--track');
  const fillColor = themeColor(gaugeColorVar(colorClass), canvas);
  const clamped = Math.max(0, Math.min(value / max, 1));
  if (shape === 'ring') {
    drawGaugeRing(ctx, { width: cssWidth, height: cssHeight, lineWidth, lineCap, trackColor, fillColor }, clamped);
    return;
  }

  const margin = 4;
  const cx = cssWidth / 2;
  const cy = cssHeight - margin - lineWidth / 2;
  // The radius must fit both horizontally (half the width) and vertically
  // (the full height above the baseline), always leaving room for the
  // stroke's half-width plus a small margin, so the top of the arc is
  // never clipped even when the canvas is much wider than it is tall.
  const radius = Math.max(
    4,
    Math.min(cssWidth / 2 - lineWidth / 2 - margin, cy - lineWidth / 2 - margin),
  );
  const startAngle = Math.PI; // left (9 o'clock)
  const endAngle = 2 * Math.PI; // right (3 o'clock), via the top

  // Background track (full top semicircle).
  ctx.beginPath();
  ctx.arc(cx, cy, radius, startAngle, endAngle, false);
  ctx.lineWidth = lineWidth;
  ctx.strokeStyle = trackColor;
  ctx.lineCap = lineCap;
  ctx.stroke();

  // Value arc (proportional sweep from the left).
  ctx.beginPath();
  ctx.arc(cx, cy, radius, startAngle, startAngle + Math.PI * clamped, false);
  ctx.lineWidth = lineWidth;
  ctx.strokeStyle = fillColor;
  ctx.lineCap = lineCap;
  ctx.stroke();
}

import { useReducedMotion } from "motion/react";

import { useLayoutEffect, useRef, useState } from "react";

import { ACCENT_FILL, ACCENT_SHAPE, WHITE_SHAPE } from "@/components/layout/aura-logo";

type Point = [x: number, y: number];

const POINTS = 160;
const WAIT = 900; // The posters have fanned out by then
const MORPH = 750;

// The 0 and the warning sign are drawn in the logo's 55 x 55 box
const CENTER = 27.59;
const OUTER = [16.4, 20.6];
const INNER = [7.8, 12.6];

// halfZero is the left or right half of the 0. The halves overlap a little, so there's no line between them.
const halfZero = (side: -1 | 1) => {
  const x = CENTER - side * 0.3;
  const [top, bottom] = [CENTER - OUTER[1], CENTER + OUTER[1]];
  const [innerTop, innerBottom] = [CENTER - INNER[1], CENTER + INNER[1]];
  const out = side === 1 ? 1 : 0;
  return [
    `M ${x} ${top}`,
    `A ${OUTER[0]} ${OUTER[1]} 0 0 ${out} ${x} ${bottom}`,
    `L ${x} ${innerBottom}`,
    `A ${INNER[0]} ${INNER[1]} 0 0 ${1 - out} ${x} ${innerTop}`,
    "Z",
  ].join(" ");
};

// The warning sign is Lucide's TriangleAlert, a little smaller than the box
const ICON_SCALE = 1.9;
const ICON_OFFSET = CENTER - 12 * ICON_SCALE;

// halfTriangle is the line down the left or right side of the warning sign, from its top to the middle of its bottom
const halfTriangle = (side: -1 | 1) => {
  const x = (fromCenter: number) => 11.99 + side * fromCenter;
  const out = side === 1 ? 1 : 0;
  return `M ${x(-0.1)} 2.99 A 2 2 0 0 ${out} ${x(1.74)} 4 L ${x(9.74)} 18 A 2 2 0 0 ${out} ${x(8.01)} 21 L ${x(-0.1)} 21`;
};

// pointsOn are points spread evenly along a shape's edge, or along a line with its end
const pointsOn = (shape: string, count = POINTS, isLine = false) => {
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", shape);
  const length = path.getTotalLength();
  return Array.from({ length: count }, (_, i): Point => {
    const { x, y } = path.getPointAtLength((length * i) / (isLine ? count - 1 : count));
    return [x, y];
  });
};

// outlineOf is the edge of a line that's 2 wide, down one side of it and back up the other
const outlineOf = (line: string) => {
  const points = pointsOn(line, POINTS / 2, true);
  const beside = (offset: number) =>
    points.map(([x, y], i): Point => {
      const [beforeX, beforeY] = points[Math.max(i - 1, 0)];
      const [afterX, afterY] = points[Math.min(i + 1, points.length - 1)];
      const length = Math.hypot(afterX - beforeX, afterY - beforeY) || 1;
      return [x - ((afterY - beforeY) / length) * offset, y + ((afterX - beforeX) / length) * offset];
    });
  return [...beside(1), ...beside(-1).reverse()].map(([x, y]): Point => [
    ICON_OFFSET + x * ICON_SCALE,
    ICON_OFFSET + y * ICON_SCALE,
  ]);
};

// Where the small logo draws its shapes
const inLogo =
  (left: number) =>
  ([x, y]: Point): Point => [
    1.26246 * (1.0555702 * x + left) - 18.77461,
    1.26246 * (-1.0555702 * y - 5.20133) + 52.545894,
  ];

// lineUp turns the end shape's points so each one starts as close to its place as it can, which stops the shape twisting
const lineUp = (from: Point[], to: Point[]) => {
  let best = to;
  let bestDistance = Infinity;
  for (const points of [to, [...to].reverse()]) {
    for (let turn = 0; turn < POINTS; turn++) {
      const distance = from.reduce((sum, [x, y], i) => {
        const [toX, toY] = points[(i + turn) % POINTS];
        return sum + (x - toX) ** 2 + (y - toY) ** 2;
      }, 0);
      if (distance >= bestDistance) continue;
      bestDistance = distance;
      best = [...points.slice(turn), ...points.slice(0, turn)];
    }
  }
  return best;
};

const toPath = (points: Point[]) => `M${points.map(([x, y]) => `${x.toFixed(2)} ${y.toFixed(2)}`).join("L")}Z`;

const between = (from: Point[], to: Point[], progress: number) =>
  toPath(from.map(([x, y], i) => [x + (to[i][0] - x) * progress, y + (to[i][1] - y) * progress]));

const easeInOut = (t: number) => (t < 0.5 ? 4 * t ** 3 : 1 - (-2 * t + 2) ** 3 / 2);

// LogoMorph is the aura logo, whose two shapes turn into the two halves of something else
function LogoMorph({
  halves,
  colors,
  className,
  children,
}: {
  halves: (side: -1 | 1) => Point[]; // The edge of the left or right half
  colors: { white: string; accent: string; end: string }; // The logo's two shapes, and what they turn into
  className?: string;
  children?: React.ReactNode; // Shown once the halves are in place
}) {
  const reduceMotion = useReducedMotion();
  const whiteRef = useRef<SVGPathElement>(null);
  const accentRef = useRef<SVGPathElement>(null);
  const [done, setDone] = useState(false);
  const { white: whiteColor, accent: accentColor, end: endColor } = colors;

  useLayoutEffect(() => {
    const white = whiteRef.current;
    const accent = accentRef.current;
    if (!white || !accent) return;

    // The white shape is on the right of the logo, the purple one on the left
    if (reduceMotion) {
      white.setAttribute("d", toPath(halves(1)));
      accent.setAttribute("d", toPath(halves(-1)));
      white.style.fill = accent.style.fill = endColor;
      setDone(true);
      return;
    }

    const shapes = [
      { path: white, from: pointsOn(WHITE_SHAPE).map(inLogo(59.3183)), to: halves(1) },
      { path: accent, from: pointsOn(ACCENT_SHAPE).map(inLogo(14.144745)), to: halves(-1) },
    ].map(({ path, from, to }) => ({ path, from, to: lineUp(from, to) }));
    const draw = (progress: number) =>
      shapes.forEach(({ path, from, to }) => path.setAttribute("d", between(from, to, progress)));

    draw(0);
    white.style.fill = whiteColor;
    accent.style.fill = accentColor;

    let frame = 0;
    let start = 0;
    const step = (now: number) => {
      start ||= now;
      const time = Math.min((now - start) / MORPH, 1);
      draw(easeInOut(time));
      if (time < 1) frame = requestAnimationFrame(step);
      else setDone(true);
    };
    const timer = setTimeout(() => {
      white.style.fill = accent.style.fill = endColor;
      frame = requestAnimationFrame(step);
    }, WAIT);
    return () => {
      clearTimeout(timer);
      cancelAnimationFrame(frame);
    };
  }, [reduceMotion, halves, whiteColor, accentColor, endColor]);

  return (
    <svg viewBox="0 0 55.18 55.18" className={className}>
      <path ref={whiteRef} className="transition-[fill] duration-700" />
      <path ref={accentRef} className="transition-[fill] duration-700" />
      {done && children}
    </svg>
  );
}

const zeroHalf = (side: -1 | 1) => pointsOn(halfZero(side));
const ZERO_COLORS = { white: "#ffffff", accent: ACCENT_FILL, end: "var(--primary-dynamic)" };

// LogoToZero is the logo turning into a 0
export function LogoToZero({ className }: { className?: string }) {
  return <LogoMorph halves={zeroHalf} colors={ZERO_COLORS} className={className} />;
}

const warningHalf = (side: -1 | 1) => outlineOf(halfTriangle(side));
const WARNING_COLORS = { white: "currentColor", accent: "currentColor", end: "currentColor" };

// LogoToWarning is the logo turning into a warning sign, in the text's color
export function LogoToWarning({ className }: { className?: string }) {
  return (
    <LogoMorph halves={warningHalf} colors={WARNING_COLORS} className={className}>
      {/* The exclamation mark pops in once the triangle is there */}
      <g transform={`translate(${ICON_OFFSET} ${ICON_OFFSET}) scale(${ICON_SCALE})`}>
        <path
          d="M12 9v4M12 17h.01"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
          className="origin-center animate-in fade-in-0 zoom-in-50 duration-300 ease-[cubic-bezier(0.34,1.56,0.64,1)] [transform-box:fill-box] motion-reduce:animate-none"
        />
      </g>
    </LogoMorph>
  );
}

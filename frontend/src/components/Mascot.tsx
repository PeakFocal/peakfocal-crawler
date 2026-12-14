// SPDX-License-Identifier: Apache-2.0
// The chameleon: a side view, drawn once and coloured by what the app is
// doing (brand guideline sections 6 and 9). The skin colour and the face
// follow the state, so the picture always says what the text beside it says.
// It is flat (solid fills and ink lines), decorative (aria-hidden: the text
// next to it carries the meaning), and its motion stops when the system asks
// for reduced motion (styles.css).

import { colors } from "../theme/tokens";
import { cx } from "./ui";

export type Mood =
  /** Lime: the default, opening and healthy states. */
  | "default"
  /** Blue: crawling, information. */
  | "crawling"
  /** Blue, eyes closed: nothing to show yet. */
  | "calm"
  /** Green: done, nothing wrong. */
  | "happy"
  /** Amber: something needs a look. */
  | "warn"
  /** Red: something failed. */
  | "error";

export type Motion = "swivel" | "blink" | "tail" | "sway";

type Tone = { skin: string; dark: string; light: string };

// dark: spikes and feet; light: the stripes and belly line.
const tones = {
  lime: { skin: colors.accent, dark: "#a0c154", light: "#e9f9c3" },
  blue: { skin: colors.info, dark: "#6886c4", light: "#cddcfb" },
  green: { skin: colors.ok, dark: "#59a97b", light: "#c5edd7" },
  amber: { skin: colors.warn, dark: "#c08648", light: "#f9dcbd" },
  red: { skin: colors.error, dark: "#c06262", light: "#f9caca" },
} satisfies Record<string, Tone>;

const toneOf: Record<Mood, Tone> = {
  default: tones.lime,
  crawling: tones.blue,
  calm: tones.blue,
  happy: tones.green,
  warn: tones.amber,
  error: tones.red,
};

const ink = colors.bg;

/** The face: far eye, mouth and near eye, by mood. Returned in drawing order. */
function Face({ mood, t }: { mood: Mood; t: Tone }) {
  const eyeBase = (cx_: number, cy: number, r: number) => (
    <circle className="sk" cx={cx_} cy={cy} r={r} fill={t.skin} stroke={ink} strokeWidth={3} />
  );
  const stroke = { fill: "none", stroke: ink, strokeLinecap: "round" } as const;
  const head = (
    <>
      <path
        className="sk"
        d="M106 58 L120 30 L136 48 C148 52 156 62 154 74 C152 84 140 90 126 90 C114 90 106 84 106 74 Z"
        fill={t.skin}
      />
      <path d="M120 31 C118 42 114 52 108 60" fill="none" stroke={t.dark} strokeWidth={2.5} strokeLinecap="round" />
    </>
  );
  const nostril = <circle cx={150} cy={66} r={1.6} fill={ink} />;
  const mouth = (d: string, extra?: object) => <path d={d} {...stroke} strokeWidth={2.6} {...extra} />;

  if (mood === "happy")
    return (
      <>
        <g className="eyeF">
          {eyeBase(142, 51, 9)}
          <path d="M136 54 Q142 46 148 54" {...stroke} strokeWidth={2.6} />
        </g>
        {head}
        {mouth("M154 73 C147 83 134 85 123 78")}
        {nostril}
        <g className="eyeN">
          {eyeBase(128, 62, 13)}
          <path d="M118 66 Q128 54 138 66" {...stroke} strokeWidth={3} />
        </g>
      </>
    );
  if (mood === "calm")
    return (
      <>
        <g className="eyeF">
          {eyeBase(142, 51, 9)}
          <path d="M135 52 Q142 57 149 52" {...stroke} strokeWidth={2.6} />
        </g>
        {head}
        {mouth("M153 76 C146 80 136 82 126 80")}
        {nostril}
        <g className="eyeN">
          {eyeBase(128, 62, 13)}
          <path d="M117 63 Q128 70 139 63" {...stroke} strokeWidth={3} />
        </g>
      </>
    );
  if (mood === "error")
    return (
      <>
        <g className="eyeF">
          {eyeBase(142, 51, 9)}
          <path d="M138 48 L146 54 M146 48 L138 54" {...stroke} strokeWidth={2.6} />
        </g>
        {head}
        <path d="M154 73 C146 78 136 80 128 78 C134 88 148 88 154 73 Z" fill={ink} />
        {nostril}
        <g className="eyeN">
          {eyeBase(128, 62, 13)}
          <path
            d="M128 62 a2 2 0 0 1 4 0 a4 4 0 0 1 -8 0 a6 6 0 0 1 12 0 a8 8 0 0 1 -16 0"
            {...stroke}
            strokeWidth={2.2}
          />
        </g>
      </>
    );
  if (mood === "warn")
    return (
      <>
        <g className="eyeF">
          {eyeBase(142, 51, 9)}
          <g className="pF">
            <circle cx={142} cy={54} r={3.2} fill={ink} />
          </g>
        </g>
        {head}
        {mouth("M153 81 C146 76 136 78 127 83")}
        {nostril}
        <g className="eyeN">
          {eyeBase(128, 62, 13)}
          <g className="pN">
            <circle cx={128} cy={64.4} r={8} fill="none" stroke={t.dark} strokeWidth={2.4} />
            <circle cx={128} cy={66} r={4.5} fill={ink} />
            <circle cx={129.6} cy={64.4} r={1.4} fill="#ffffff" />
          </g>
        </g>
        <path d="M114 56 L139 49" {...stroke} strokeWidth={3} />
      </>
    );
  // default and crawling: eyes open and looking about.
  return (
    <>
      <g className="eyeF">
        {eyeBase(142, 51, 9)}
        <g className="pF">
          <circle cx={144} cy={48} r={3.2} fill={ink} />
        </g>
      </g>
      {head}
      {mouth("M153 76 C146 80 136 82 126 80")}
      {nostril}
      <g className="eyeN">
        {eyeBase(128, 62, 13)}
        <g className="pN">
          <circle cx={128} cy={62} r={8} fill="none" stroke="#ffffff" strokeWidth={2.6} />
          <circle cx={128} cy={62} r={4.5} fill={ink} />
          <circle cx={129.6} cy={60.4} r={1.4} fill="#ffffff" />
        </g>
      </g>
    </>
  );
}

/**
 * The chameleon at a width in pixels. mood sets the colour and the face;
 * motion picks which small movements play (none by default). Use one in a
 * view, beside the thing it points at.
 */
export function Mascot({
  mood = "default",
  width = 112,
  motion = [],
  className,
}: {
  mood?: Mood;
  width?: number;
  motion?: Motion[];
  className?: string;
}) {
  const t = toneOf[mood];
  return (
    <span aria-hidden className={cx("pfm", ...motion.map((m) => `a-${m}`), className)} data-mood={mood}>
      <svg aria-hidden="true" width={width} height={Math.round((width * 108) / 168)} viewBox="2 14 168 108">
        <g className="all">
          <path d="M4 106 H166" stroke="#4a4f58" strokeWidth={5} strokeLinecap="round" fill="none" />
          <g className="tail">
            <path
              className="skS"
              d="M50 82 C30 84 16 96 22 108 C28 118 46 114 44 102 C42 94 32 96 34 102"
              fill="none"
              stroke={t.skin}
              strokeWidth={9}
              strokeLinecap="round"
            />
          </g>
          <path className="skS" d="M58 86 L54 103" stroke={t.skin} strokeWidth={7} strokeLinecap="round" />
          <ellipse cx={54} cy={106} rx={5.5} ry={3} fill={t.dark} />
          <path
            className="sk"
            d="M44 78 C46 58 64 46 86 47 C98 48 106 52 112 58 L116 86 C104 94 70 96 54 90 C47 87 44 83 44 78 Z"
            fill={t.skin}
          />
          <path
            d="M58 55 L62 48 L66 53 Z M70 50 L74 43 L78 48 Z M84 48 L88 41 L92 47 Z M97 50 L101 44 L104 52 Z"
            fill={t.dark}
          />
          <path
            d="M62 62 C66 70 64 78 66 87 M76 57 C80 67 78 78 80 91 M90 55 C94 66 92 78 94 91"
            fill="none"
            stroke={t.light}
            strokeWidth={3}
            strokeLinecap="round"
            opacity={0.9}
          />
          <path d="M54 89 C70 94 100 93 113 87" fill="none" stroke={t.light} strokeWidth={3} strokeLinecap="round" />
          <path className="skS" d="M98 88 L102 103" stroke={t.skin} strokeWidth={7} strokeLinecap="round" />
          <ellipse cx={102} cy={106} rx={5.5} ry={3} fill={t.dark} />
          <Face mood={mood} t={t} />
        </g>
      </svg>
    </span>
  );
}

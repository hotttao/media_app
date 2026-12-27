// These geometric covers are derived from the stable ID, not from the profile.
// They never fetch or infer a product image.
const palettes = [
  ["#f9d7c7", "#ff8758", "#b43938", "#fff4cb"],
  ["#e1d8fd", "#a898f0", "#503585", "#f8edce"],
  ["#cde7df", "#72bea6", "#0f6060", "#f8e394"],
  ["#fce2a3", "#ffb838", "#9d4e38", "#fffbdd"],
  ["#d3e7fa", "#86b6e5", "#294f9c", "#fff2e0"],
  ["#f6d7e7", "#e698b1", "#913177", "#fff0cd"],
];
function hash(id: string) {
  let value = 0;
  for (const ch of id) value = (Math.imul(31, value) + ch.charCodeAt(0)) >>> 0;
  return value;
}
export function scopeColor(id: string) {
  return palettes[hash(id) % palettes.length][2];
}
export function AssetArt({ id }: { id: string }) {
  const value = hash(id);
  const [bg, light, ink, paper] = palettes[value % palettes.length];
  const shape = (value >>> 6) % 5;
  return (
    <svg className="ma-cover" aria-hidden="true" viewBox="0 0 320 176" preserveAspectRatio="xMidYMid slice">
      <rect width="320" height="176" fill={bg} />
      {shape === 0 && (
        <>
          <circle cx="232" cy="69" r="121" fill={light} />
          <path d="M64 180v-68a64 64 0 0 1 128 0v68Z" fill={ink} />
          <circle cx="192" cy="86" r="33" fill={paper} />
          <path d="M0 176V85a91 91 0 0 1 91 91Z" fill={light} />
          <g fill="none" stroke={paper} strokeWidth="1.3">
            {[16, 26, 36, 46, 56, 66, 76].map((r) => (
              <circle key={r} cx="290" cy="183" r={r} />
            ))}
          </g>
        </>
      )}
      {shape === 1 && (
        <>
          <circle cx="80" cy="108" r="145" fill={light} />
          <g transform="translate(154 90) rotate(24)">
            {[0, 45, 90, 135].map((deg) => (
              <rect
                key={deg}
                x="-28"
                y="-110"
                width="56"
                height="220"
                rx="28"
                transform={`rotate(${deg})`}
                fill={ink}
              />
            ))}
          </g>
          <circle cx="154" cy="90" r="30" fill={paper} />
          <circle cx="290" cy="146" r="54" fill={light} />
        </>
      )}
      {shape === 2 && (
        <>
          <circle cx="156" cy="79" r="61" fill={paper} />
          <path d="M-20 91Q65 12 158 92T350 78V200H-20Z" fill={light} />
          <path d="M-20 175Q55 207 145 122T350 100V200H-20Z" fill={ink} />
          <g fill="none" stroke={paper}>
            {[0, 8, 16, 24, 32, 40].map((v) => (
              <path key={v} transform={`translate(0 ${v})`} d="M-20 112Q67 43 155 121T355 104" />
            ))}
          </g>
        </>
      )}
      {shape === 3 && (
        <g transform="rotate(-29 160 88)">
          <rect x="22" y="-93" width="90" height="280" rx="45" fill={light} />
          <rect x="115" y="-22" width="90" height="280" rx="45" fill={ink} />
          <rect x="208" y="-93" width="90" height="217" rx="45" fill={light} />
          <circle cx="160" cy="27" r="27" fill={paper} />
          <circle cx="253" cy="176" r="43" fill={paper} />
        </g>
      )}
      {shape === 4 && (
        <>
          <path d="M0 176V86A90 90 0 0 1 90 176M90 176A115 115 0 0 1 205 61V176" fill={ink} />
          <path d="M86 0h119a119 119 0 0 1-119 119ZM205 61a115 115 0 0 1 115 115H205Z" fill={light} />
          <circle cx="259" cy="23" r="48" fill={paper} />
        </>
      )}
    </svg>
  );
}

export function BrandMark() {
  return (
    <svg width="33" height="33" viewBox="0 0 36 36" aria-hidden="true">
      <rect x="1" y="2" width="34" height="32" rx="10" fill="#ffc93c" />
      <path d="M7 24V12l6-3 5 8 5-8 6 3v12l-5 3V16l-6 10-6-10v11Z" fill="#1a1a1a" />
      <path d="m18 17 5-8 2.6 4.5L18 26Z" fill="#986700" />
    </svg>
  );
}

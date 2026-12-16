const TINTS = ["#F1E3D6", "#E3E8F1", "#E3EEE6", "#EDE3F1", "#F1EDE3"];

function tint(seed: string) {
  let h = 0;
  for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0;
  return TINTS[h % TINTS.length];
}

export function Avatar({ email, size = 28 }: { email: string; size?: number }) {
  const initial = (email || "?").trim().charAt(0).toUpperCase() || "?";
  return (
    <span
      aria-hidden="true"
      style={{
        width: size,
        height: size,
        borderRadius: "50%",
        background: tint(email),
        color: "#1e1a16",
        display: "inline-grid",
        placeItems: "center",
        fontSize: Math.round(size * 0.42),
        fontWeight: 600,
        flex: "none",
      }}
    >
      {initial}
    </span>
  );
}

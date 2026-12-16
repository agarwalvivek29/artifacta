const TINTS = ["#DCE5FB", "#E3E8F1", "#DCEFE6", "#E8E1F6", "#F3E9DC"];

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
        color: "#0f1726",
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

/** The ArtifactA mark: ink tile, serif "a", cobalt dot. */
export function Mark({ size = 26 }: { size?: number }) {
  return (
    <span
      aria-hidden="true"
      style={{
        width: size,
        height: size,
        borderRadius: 8,
        background: "var(--ink)",
        color: "var(--ink-inverse)",
        display: "inline-grid",
        placeItems: "center",
        fontFamily: "var(--font-serif)",
        fontSize: size * 0.73,
        lineHeight: 1,
        paddingBottom: 2,
        position: "relative",
        flex: "none",
      }}
    >
      a
      <span
        style={{
          position: "absolute",
          right: 4,
          bottom: 4,
          width: 5,
          height: 5,
          borderRadius: "50%",
          background: "var(--accent-bright)",
        }}
      />
    </span>
  );
}

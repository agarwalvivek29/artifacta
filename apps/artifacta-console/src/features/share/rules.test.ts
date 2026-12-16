import { checkLabel, normalizeVis, validEmail } from "./rules";

describe("sharing rules", () => {
  it("falls back to private for unknown visibility (fail closed)", () => {
    expect(normalizeVis("org")).toBe("org");
    expect(normalizeVis("VISIBILITY_ORG")).toBe("private");
    expect(normalizeVis(undefined)).toBe("private");
    expect(normalizeVis(3)).toBe("private");
  });

  it("validates custom subdomain names like the server", () => {
    expect(checkLabel("", "").state).toBe("idle");
    expect(checkLabel("my-page", "my-page").state).toBe("claimed");
    expect(checkLabel("My-Page", "").state).toBe("ok");
    expect(checkLabel("-bad", "").state).toBe("bad");
    expect(checkLabel("bad-", "").state).toBe("bad");
    expect(checkLabel("admin", "").state).toBe("bad");
    expect(checkLabel("a".repeat(64), "").state).toBe("bad");
  });

  it("validates emails", () => {
    expect(validEmail("a@b.co")).toBe(true);
    expect(validEmail("nope")).toBe(false);
  });
});

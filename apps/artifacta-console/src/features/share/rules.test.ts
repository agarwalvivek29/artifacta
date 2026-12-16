import {
  checkLabel,
  generalFrom,
  normalizeVis,
  splitEmails,
  validEmail,
  visibilityFor,
} from "./rules";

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

describe("general access", () => {
  it("maps visibility to general access and back", () => {
    expect(generalFrom("private")).toBe("restricted");
    expect(generalFrom("invited")).toBe("restricted");
    expect(generalFrom("org")).toBe("org");
    expect(visibilityFor("restricted", 0)).toBe("private");
    expect(visibilityFor("restricted", 2)).toBe("invited");
    expect(visibilityFor("link", 0)).toBe("link");
  });

  it("splits pasted lists of emails", () => {
    expect(splitEmails(" A@x.com, b@y.com;c@z.com\nd@w.com ")).toEqual([
      "a@x.com",
      "b@y.com",
      "c@z.com",
      "d@w.com",
    ]);
  });
});

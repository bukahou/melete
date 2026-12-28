import { describe, expect, it } from "vitest";
import { takeTrip, withTrip } from "./signInTrip";

const trip = (key: string, returnTo = "/me") => ({ key, returnTo });

describe("去第三方登录的一趟", () => {
  it("记下、取走，只认一次；几趟同时开着时各取各的", () => {
    const cookie = withTrip(withTrip(null, { ...trip("a"), confirming: "u1" }), trip("b", "/banks/x?tab=1"));
    const first = takeTrip(cookie, "a");
    expect(first.trip).toEqual({ key: "a", returnTo: "/me", confirming: "u1" });
    expect(takeTrip(first.rest, "a").trip).toBeNull();
    const second = takeTrip(first.rest, "b");
    expect(second.trip?.returnTo).toBe("/banks/x?tab=1");
    expect(second.rest).toBeNull();
  });

  it("对不上的取不到，也不动别的", () => {
    const cookie = withTrip(null, trip("a"));
    for (const key of ["b", "", null]) expect(takeTrip(cookie, key)).toEqual({ trip: null, rest: cookie });
    for (const broken of [null, "", "not json", "{}", '[{"key":""}]', '[{"key":"a"}]', "[null,1]"]) expect(takeTrip(broken, "a").trip).toBeNull();
    expect(takeTrip('[{"key":"","returnTo":"/"}]', "").trip).toBeNull();
  });

  it("太多时丢掉最早的；装得进一个 cookie", () => {
    let cookie: string | null = null;
    for (let i = 0; i < 9; i++) cookie = withTrip(cookie, trip(`k${i}`));
    expect(takeTrip(cookie, "k3").trip).toBeNull();
    expect(takeTrip(cookie, "k4").trip).not.toBeNull();
    for (let i = 0; i < 9; i++) cookie = withTrip(cookie, trip(`long${i}`, `/${"长".repeat(100)}`));
    expect(encodeURIComponent(cookie!).length).toBeLessThan(3_600);
    expect(takeTrip(cookie, "long8").trip).not.toBeNull();
    expect(takeTrip(withTrip(cookie, trip("huge", `/${"x".repeat(5_000)}`)), "huge").trip?.returnTo).toBe("/");
  });
});

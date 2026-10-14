import { describe, expect, it } from "vitest";
import { errorCode, isStatus, RequestError, toRequestError } from "./client";

const response = (status: number) => new Response(null, { status });

describe("toRequestError", () => {
  it("maps validation details to field names", () => {
    const err = toRequestError(
      {
        code: "validation_failed",
        message: "validation failed",
        errors: [{ location: "body.title", message: "required" }],
      },
      response(422),
    );
    expect(err.code).toBe("validation_failed");
    expect(err.fields).toEqual(["title"]);
  });

  it("maps invalid_<field> codes to that field", () => {
    const err = toRequestError(
      { code: "invalid_title", message: "title: required" },
      response(422),
    );
    expect(err.fields).toEqual(["title"]);
  });

  it("falls back to internal when the body is not an API error", () => {
    expect(toRequestError(undefined, response(502)).code).toBe("internal");
  });
});

describe("errorCode", () => {
  it("treats fetch failures as network errors", () => {
    expect(errorCode(new TypeError("Failed to fetch"))).toBe("network");
    expect(errorCode(new RequestError("conflict", "conflict", []))).toBe("conflict");
    expect(errorCode("weird")).toBe("internal");
  });
});

describe("guards", () => {
  it("accepts only known values", () => {
    expect(isStatus("on_hold")).toBe(true);
    expect(isStatus("toString")).toBe(false);
  });
});

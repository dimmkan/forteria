import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import type { Branch, Tag } from "../src/api";
import MarkdownView from "../src/components/MarkdownView.vue";
import {
  parseProjectRoute,
  repositoryFileURL,
  repositoryPath,
  resolveRef,
  validRepositoryRoutePath,
} from "../src/repository";

const branches = [
  { name: "main" },
  { name: "feature" },
  { name: "feature/nested" },
  { name: "same/name" },
] as Branch[];
const tags = [{ name: "same/name" }, { name: "release/v1" }] as Tag[];

describe("repository routes", () => {
  it("parses nested project routes", () => {
    expect(
      parseProjectRoute("group/sub/project/-/tree/feature/nested/docs/a"),
    ).toEqual({
      projectPath: "group/sub/project",
      action: "tree",
      tail: "feature/nested/docs/a",
    });
    expect(
      parseProjectRoute("group/sub/project/-/settings/general").action,
    ).toBe("settings");
  });

  it("resolves the longest real ref and preserves ambiguous ref types", () => {
    expect(resolveRef("feature/nested/docs/a", branches, tags)).toEqual({
      ref: "feature/nested",
      type: "heads",
      path: "docs/a",
    });
    expect(resolveRef("same/name/docs/a", branches, tags).type).toBe("heads");
    expect(resolveRef("same/name/docs/a", branches, tags, "tags")).toEqual({
      ref: "same/name",
      type: "tags",
      path: "docs/a",
    });
    expect(resolveRef("release/v1", branches, tags, "tags", false).ref).toBe(
      "release/v1",
    );
    expect(resolveRef("01234567", branches, tags).type).toBe("");
    expect(
      resolveRef("0123456789abcdef0123456789abcdef01234567", branches, tags)
        .type,
    ).toBe("commit");
  });

  it("encodes every repository segment without losing slashes", () => {
    const path = repositoryPath(
      "group/sub/project",
      "blob",
      "feature/nested",
      "unicode/файл #%? 100%.txt",
      "heads",
    );
    expect(path).toBe(
      "/group/sub/project/-/blob/feature/nested/unicode/%D1%84%D0%B0%D0%B9%D0%BB%20%23%25%3F%20100%25.txt?ref_type=heads",
    );
    expect(
      repositoryFileURL(1, "unicode/файл #%? 100%.txt", "main", "raw"),
    ).toContain("100%25.txt/raw");
  });

  it("rejects traversal in repository paths", () => {
    expect(validRepositoryRoutePath("../secret")).toBe(false);
    expect(validRepositoryRoutePath("docs/../../secret")).toBe(false);
    expect(validRepositoryRoutePath("docs/literal%2Fname")).toBe(true);
  });
});

describe("safe Markdown subset", () => {
  it("escapes raw HTML and rejects active URLs", () => {
    const wrapper = mount(MarkdownView, {
      props: {
        content:
          "# Title\n<script>alert(1)</script>\n[bad](javascript:alert(1))\n[file](docs/a%20b.md)\n![svg](image.svg)",
        projectID: 1,
        projectPath: "group/project",
        refName: "main",
      },
      global: {
        stubs: {
          RouterLink: { props: ["to"], template: '<a :href="to"><slot /></a>' },
        },
      },
    });
    expect(wrapper.find("script").exists()).toBe(false);
    expect(wrapper.find('a[href^="javascript:"]').exists()).toBe(false);
    expect(wrapper.find("img").exists()).toBe(false);
    expect(wrapper.text()).toContain("<script>alert(1)</script>");
    expect(wrapper.find('a[href*="/docs/a%20b.md"]').exists()).toBe(true);
  });
});

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { ancestorBreadcrumbs } from "../src/breadcrumbs";
import AppBreadcrumbs from "../src/components/AppBreadcrumbs.vue";

const ancestors = [
  {
    id: 1,
    name: "Public root",
    path: "root",
    full_path: "root",
    web_url: "/groups/root",
  },
  {
    id: 2,
    name: "Readable parent",
    path: "parent",
    full_path: "root/parent",
    web_url: "/groups/root/parent",
  },
];

function mountCrumbs(truncated: boolean) {
  return mount(AppBreadcrumbs, {
    props: {
      items: [
        ...ancestorBreadcrumbs(ancestors, truncated),
        { text: "Current child" },
      ],
    },
    global: {
      stubs: {
        RouterLink: { props: ["to"], template: '<a :href="to"><slot /></a>' },
      },
    },
  });
}

describe("authorization-aware breadcrumbs", () => {
  it("renders every readable ancestor as a separate link and current plain text", () => {
    const wrapper = mountCrumbs(false);
    expect(wrapper.findAll("a")).toHaveLength(2);
    expect(wrapper.get('a[href="/groups/root"]').text()).toBe("Public root");
    expect(wrapper.get('a[href="/groups/root/parent"]').text()).toBe(
      "Readable parent",
    );
    expect(wrapper.find("a:last-of-type").text()).toBe("Readable parent");
    expect(wrapper.text()).toContain("Current child");
    expect(wrapper.find('[aria-current="page"]').text()).toBe("Current child");
    expect(wrapper.text()).not.toContain("…");
  });

  it("uses only an unlinked ellipsis for a hidden chain", () => {
    const wrapper = mountCrumbs(true);
    expect(wrapper.text()).toContain("…");
    expect(wrapper.findAll("a")).toHaveLength(2);
    expect(wrapper.findAll('[aria-current="page"]')).toHaveLength(1);
  });

  it("keeps the current crumb when no ancestors are returned", () => {
    const wrapper = mount(AppBreadcrumbs, {
      props: { items: [{ text: "Current project" }] },
    });
    expect(wrapper.text()).toBe("Current project");
    expect(wrapper.findAll("a")).toHaveLength(0);
  });
});

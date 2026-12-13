import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import BaseButton from "../src/components/BaseButton.vue";
import BaseInput from "../src/components/BaseInput.vue";

describe("BaseButton", () => {
  it("emits clicks and respects loading state", async () => {
    const wrapper = mount(BaseButton, { slots: { default: "Save" } });
    await wrapper.trigger("click");
    expect(wrapper.emitted("click")).toHaveLength(1);
    await wrapper.setProps({ loading: true });
    expect(wrapper.attributes("disabled")).toBeDefined();
    expect(wrapper.attributes("aria-busy")).toBe("true");
  });
});

describe("BaseInput", () => {
  it("links an error to the input and emits edits", async () => {
    const wrapper = mount(BaseInput, {
      props: { id: "name", label: "Name", modelValue: "", error: "Required" },
    });
    const input = wrapper.get("input");
    expect(input.attributes("aria-invalid")).toBe("true");
    expect(input.attributes("aria-describedby")).toBe("name-error");
    await input.setValue("Forteria");
    expect(wrapper.emitted("update:modelValue")?.[0]).toEqual(["Forteria"]);
  });
});

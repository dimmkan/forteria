<script lang="ts">
import { defineComponent, h, type VNodeChild } from "vue";
import { RouterLink } from "vue-router";
import { repositoryFileURL, repositoryPath } from "../repository";

export default defineComponent({
  name: "MarkdownView",
  props: {
    content: { type: String, required: true },
    projectID: { type: Number, required: true },
    projectPath: { type: String, required: true },
    refName: { type: String, required: true },
    refType: { type: String, default: "" },
    basePath: { type: String, default: "" },
  },
  setup(props) {
    function inline(text: string): VNodeChild[] {
      const result: VNodeChild[] = [];
      const pattern =
        /(!?\[[^\]]*\]\([^)]+\)|`[^`]+`|\*\*[^*]+\*\*|\*[^*]+\*)/g;
      let offset = 0;
      for (const match of text.matchAll(pattern)) {
        const index = match.index ?? 0;
        if (index > offset) result.push(text.slice(offset, index));
        const token = match[0];
        if (token.startsWith("`")) {
          result.push(h("code", token.slice(1, -1)));
        } else if (token.startsWith("**")) {
          result.push(h("strong", inline(token.slice(2, -2))));
        } else if (token.startsWith("*")) {
          result.push(h("em", inline(token.slice(1, -1))));
        } else {
          const link = token.match(/^(!?)\[([^\]]*)\]\(([^)]+)\)$/);
          if (link) result.push(renderLink(link[1] === "!", link[2], link[3]));
        }
        offset = index + token.length;
      }
      if (offset < text.length) result.push(text.slice(offset));
      return result;
    }

    function renderLink(
      image: boolean,
      label: string,
      rawTarget: string,
    ): VNodeChild {
      const target = rawTarget.trim().split(/\s+/)[0] ?? "";
      if (/^https?:\/\//i.test(target)) {
        if (image) {
          return h("img", {
            src: target,
            alt: label,
            loading: "lazy",
            referrerpolicy: "no-referrer",
          });
        }
        return h(
          "a",
          {
            href: target,
            target: "_blank",
            rel: "noopener noreferrer nofollow",
          },
          label || target,
        );
      }
      const resolved = resolveRelative(target);
      if (!resolved) return label || target;
      if (image) {
        if (!/\.(png|jpe?g|gif|webp)$/i.test(resolved)) return label || target;
        return h("img", {
          src: repositoryFileURL(
            props.projectID,
            resolved,
            props.refName,
            "raw",
            true,
          ),
          alt: label,
          loading: "lazy",
        });
      }
      const action = resolved.endsWith("/") ? "tree" : "blob";
      const path = resolved.replace(/\/$/, "");
      return h(
        RouterLink,
        {
          to: repositoryPath(
            props.projectPath,
            action,
            props.refName,
            path,
            props.refType,
          ),
        },
        () => label || target,
      );
    }

    function resolveRelative(target: string): string | null {
      if (
        !target ||
        target.startsWith("#") ||
        target.startsWith("//") ||
        target.includes("\\") ||
        Array.from(target).some((character) => character.charCodeAt(0) <= 31)
      ) {
        return null;
      }
      const withoutAnchor = target.split("#", 1)[0].split("?", 1)[0];
      let decoded: string;
      try {
        decoded = decodeURIComponent(withoutAnchor);
      } catch {
        return null;
      }
      if (!decoded || decoded.includes(":")) return null;
      const parts = [...props.basePath.split("/"), ...decoded.split("/")];
      const normalized: string[] = [];
      for (const part of parts) {
        if (!part || part === ".") continue;
        if (part === "..") {
          if (!normalized.length) return null;
          normalized.pop();
        } else {
          normalized.push(part);
        }
      }
      const result = normalized.join("/");
      return result && !result.startsWith("../") ? result : null;
    }

    function renderBlocks() {
      const lines = props.content.replace(/\r\n?/g, "\n").split("\n");
      const blocks: VNodeChild[] = [];
      let index = 0;
      while (index < lines.length) {
        const line = lines[index];
        if (!line.trim()) {
          index += 1;
          continue;
        }
        if (line.trimStart().startsWith("```")) {
          const language = line.trimStart().slice(3).trim();
          const code: string[] = [];
          index += 1;
          while (
            index < lines.length &&
            !lines[index].trimStart().startsWith("```")
          ) {
            code.push(lines[index]);
            index += 1;
          }
          if (index < lines.length) index += 1;
          blocks.push(
            h(
              "pre",
              { class: "markdown-code" },
              h("code", { "data-language": language }, code.join("\n")),
            ),
          );
          continue;
        }
        const heading = line.match(/^(#{1,6})\s+(.+)$/);
        if (heading) {
          blocks.push(h(`h${heading[1].length}`, inline(heading[2])));
          index += 1;
          continue;
        }
        if (/^\s*([-*+]|\d+\.)\s+/.test(line)) {
          const ordered = /^\s*\d+\.\s+/.test(line);
          const items: VNodeChild[] = [];
          while (
            index < lines.length &&
            /^\s*([-*+]|\d+\.)\s+/.test(lines[index])
          ) {
            items.push(
              h("li", inline(lines[index].replace(/^\s*([-*+]|\d+\.)\s+/, ""))),
            );
            index += 1;
          }
          blocks.push(h(ordered ? "ol" : "ul", items));
          continue;
        }
        if (/^\s*>\s?/.test(line)) {
          const quote: string[] = [];
          while (index < lines.length && /^\s*>\s?/.test(lines[index])) {
            quote.push(lines[index].replace(/^\s*>\s?/, ""));
            index += 1;
          }
          blocks.push(h("blockquote", inline(quote.join(" "))));
          continue;
        }
        const paragraph = [line];
        index += 1;
        while (
          index < lines.length &&
          lines[index].trim() &&
          !/^(#{1,6})\s+/.test(lines[index]) &&
          !/^\s*([-*+]|\d+\.|>|```)/.test(lines[index])
        ) {
          paragraph.push(lines[index]);
          index += 1;
        }
        blocks.push(h("p", inline(paragraph.join(" "))));
      }
      return blocks;
    }

    return () => h("article", { class: "markdown-body" }, renderBlocks());
  },
});
</script>

import { u as useRepo, j as jsxRuntimeExports, L as Link, t as target } from "./index-Cc52YQ8t.js";
import { M as Markdown } from "./index-BgFTNSTW.js";
import { r as remarkGfm } from "./index-DVax6-ZU.js";
function MarkdownView({ content, path }) {
  const { scope, refName } = useRepo();
  return /* @__PURE__ */ jsxRuntimeExports.jsx("div", { className: "repo-markdown overflow-auto", children: /* @__PURE__ */ jsxRuntimeExports.jsx(
    Markdown,
    {
      remarkPlugins: [remarkGfm],
      skipHtml: true,
      components: {
        // Never fetch tracking pixels or authenticated relative URLs from repository content.
        img: ({ alt }) => /* @__PURE__ */ jsxRuntimeExports.jsxs("span", { className: "repo-sub", children: [
          alt || "图片",
          "（未加载）"
        ] }),
        a: ({ href, children }) => {
          if (!href) return /* @__PURE__ */ jsxRuntimeExports.jsx(jsxRuntimeExports.Fragment, { children });
          if (/^https?:\/\//i.test(href))
            return /* @__PURE__ */ jsxRuntimeExports.jsx("a", { href, target: "_blank", rel: "noreferrer noopener", children });
          if (href.startsWith("#")) return /* @__PURE__ */ jsxRuntimeExports.jsx(jsxRuntimeExports.Fragment, { children });
          const parts = href.startsWith("/") ? [] : path.split("/").slice(0, -1);
          try {
            for (const part of decodeURIComponent(href.split("#")[0] ?? "").split("/")) {
              if (part === "..") parts.pop();
              else if (part && part !== ".") parts.push(part);
            }
          } catch {
            return /* @__PURE__ */ jsxRuntimeExports.jsx(jsxRuntimeExports.Fragment, { children });
          }
          return /* @__PURE__ */ jsxRuntimeExports.jsx(
            Link,
            {
              ...target(scope, "code", {
                ref: refName,
                path: parts.join("/"),
                view: href.endsWith("/") ? "tree" : "blob"
              }),
              children
            }
          );
        }
      },
      children: content
    }
  ) });
}
export {
  MarkdownView as default
};

const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["./dist-DVE2IfPr.js","./index-Cc52YQ8t.js","./index-C8I5S_ai.css"])))=>i.map(i=>d[i]);
import { r as reactExports, h as headings, j as jsxRuntimeExports, d as documentTarget, s as states, B as Badge, _ as __vitePreload } from "./index-Cc52YQ8t.js";
import { M as Markdown, d as defaultUrlTransform } from "./index-BgFTNSTW.js";
import { r as remarkGfm } from "./index-DVax6-ZU.js";
function Diagram({ source }) {
  const [image, setImage] = reactExports.useState("");
  reactExports.useEffect(() => {
    let active = true;
    if (source.length < 16e3)
      void __vitePreload(async () => {
        const { renderMermaidSVG } = await import("./dist-DVE2IfPr.js");
        return { renderMermaidSVG };
      }, true ? __vite__mapDeps([0,1,2]) : void 0, import.meta.url).then(({ renderMermaidSVG }) => {
        if (!active) return;
        const svg = renderMermaidSVG(source, { bg: "#f8fafc", fg: "#334155" });
        setImage(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`);
      }).catch(() => {
        if (active) setImage("");
      });
    return () => {
      active = false;
    };
  }, [source]);
  return image ? /* @__PURE__ */ jsxRuntimeExports.jsx("img", { alt: "Mermaid 图表", className: "mx-auto max-w-full rounded", src: image }) : /* @__PURE__ */ jsxRuntimeExports.jsx("code", { children: source });
}
const raster = /^data:image\/(?:png|jpeg|gif|webp);base64,[a-zA-Z0-9+/=]+$/;
function Figure({ src, alt }) {
  const [load, setLoad] = reactExports.useState(false);
  if (!src || !src.startsWith("https://") && !raster.test(src))
    return /* @__PURE__ */ jsxRuntimeExports.jsxs("span", { className: "text-[var(--sm-text-muted)]", children: [
      alt || "图片",
      "（未同步）"
    ] });
  if (!load && !raster.test(src))
    return /* @__PURE__ */ jsxRuntimeExports.jsx(
      "button",
      {
        type: "button",
        title: src,
        className: "cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline",
        onClick: () => setLoad(true),
        children: alt ? `加载图片 · ${alt}` : "加载外部图片"
      }
    );
  return /* @__PURE__ */ jsxRuntimeExports.jsx(
    "img",
    {
      alt,
      src,
      referrerPolicy: "no-referrer",
      loading: "lazy",
      className: "my-2 max-h-[600px] max-w-full object-contain"
    }
  );
}
function DocumentBody({ doc, items, line, onOpen }) {
  const ref = reactExports.useRef(null);
  const { info, markdown, sections } = doc;
  const outline = headings(markdown);
  reactExports.useEffect(() => {
    if (line)
      ref.current?.querySelector(`[data-line="${line}"]`)?.scrollIntoView({ block: "start" });
  }, [line]);
  const heading = (Tag) => ({ children, node }) => {
    const n = node?.position?.start.line;
    const section = sections.find((s) => s.line === n);
    const state = section && states[section.status];
    if (n === 1 && Tag === "h1" && outline[0]?.label === info.title && !section)
      return /* @__PURE__ */ jsxRuntimeExports.jsx("span", { "data-line": n });
    return /* @__PURE__ */ jsxRuntimeExports.jsxs(jsxRuntimeExports.Fragment, { children: [
      /* @__PURE__ */ jsxRuntimeExports.jsxs(
        Tag,
        {
          "data-line": n,
          className: "group/heading scroll-mt-6 font-semibold leading-snug tracking-tight",
          children: [
            children,
            " ",
            state && /* @__PURE__ */ jsxRuntimeExports.jsx(Badge, { tone: state.tone, children: state.label }),
            /* @__PURE__ */ jsxRuntimeExports.jsx(
              "button",
              {
                type: "button",
                className: "ml-1 cursor-pointer text-[var(--sm-text-muted)] opacity-0 hover:underline focus:opacity-100 group-hover/heading:opacity-100",
                "aria-label": `定位第 ${n} 行`,
                onClick: () => onOpen({ doc: info.id, version: info.version, line: n }),
                children: "#"
              }
            )
          ]
        }
      ),
      section?.decision && /* @__PURE__ */ jsxRuntimeExports.jsxs("p", { className: "text-[12px] text-[var(--sm-text-muted)]", children: [
        "确认记录 · ",
        section.decision
      ] })
    ] });
  };
  return /* @__PURE__ */ jsxRuntimeExports.jsx(
    "div",
    {
      ref,
      className: "space-y-3 text-[14px] leading-[1.85] [overflow-wrap:anywhere] [&_a]:text-[var(--sm-tint-indigo-fg)] [&_a:hover]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-[var(--sm-focus-ring)] [&_blockquote]:pl-4 [&_blockquote]:text-[var(--sm-text-muted)] [&_code]:rounded [&_code]:bg-[var(--sm-bg-well)] [&_code]:px-1 [&_code]:py-0.5 [&_code]:text-[12.5px] [&_h1]:mt-7 [&_h1]:text-xl [&_h2]:mt-6 [&_h2]:text-[18px] [&_h3]:mt-5 [&_h3]:text-[16px] [&_li]:my-1 [&_ol]:list-decimal [&_ol]:pl-5 [&_pre]:overflow-auto [&_pre]:rounded-md [&_pre]:bg-[var(--sm-bg-well)] [&_pre]:p-3 [&_td]:border [&_td]:border-[var(--sm-hairline)] [&_td]:p-2 [&_th]:border [&_th]:border-[var(--sm-hairline)] [&_th]:bg-[var(--sm-bg-well)] [&_th]:p-2 [&_ul]:list-disc [&_ul]:pl-5",
      children: /* @__PURE__ */ jsxRuntimeExports.jsx(
        Markdown,
        {
          skipHtml: true,
          remarkPlugins: [remarkGfm],
          urlTransform: (url, key) => key === "src" && raster.test(url) ? url : defaultUrlTransform(url),
          components: {
            h1: heading("h1"),
            h2: heading("h2"),
            h3: heading("h3"),
            h4: heading("h4"),
            h5: heading("h5"),
            h6: heading("h6"),
            table: ({ children }) => /* @__PURE__ */ jsxRuntimeExports.jsx("div", { className: "overflow-x-auto", children: /* @__PURE__ */ jsxRuntimeExports.jsx("table", { className: "w-full text-left text-[13px]", children }) }),
            code: ({ className, children }) => className === "language-mermaid" ? /* @__PURE__ */ jsxRuntimeExports.jsx(Diagram, { source: String(children) }, String(children)) : /* @__PURE__ */ jsxRuntimeExports.jsx("code", { children }),
            img: ({ src, alt }) => /* @__PURE__ */ jsxRuntimeExports.jsx(Figure, { src, alt: alt ?? "" }, src),
            a: ({ href, children }) => {
              if (href && /^https?:\/\//i.test(href))
                return /* @__PURE__ */ jsxRuntimeExports.jsx("a", { href, target: "_blank", rel: "noreferrer", children });
              if (href?.startsWith("#")) {
                const target2 = outline.find(
                  (h) => `#${h.label.toLowerCase().replaceAll(" ", "-")}` === href
                );
                if (target2)
                  return /* @__PURE__ */ jsxRuntimeExports.jsx(
                    "button",
                    {
                      type: "button",
                      className: "cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline",
                      onClick: () => onOpen({ doc: info.id, version: info.version, line: target2.line }),
                      children
                    }
                  );
              }
              const target = documentTarget(href ?? "", info, items);
              return target ? /* @__PURE__ */ jsxRuntimeExports.jsx(
                "button",
                {
                  type: "button",
                  className: "cursor-pointer text-[var(--sm-tint-indigo-fg)] hover:underline",
                  onClick: () => onOpen({ doc: target.id }),
                  children
                }
              ) : /* @__PURE__ */ jsxRuntimeExports.jsx("span", { children });
            }
          },
          children: markdown
        }
      )
    }
  );
}
export {
  DocumentBody as default
};

import { themes as prismThemes } from "prism-react-renderer";
import type { Config } from "@docusaurus/types";
import type * as Preset from "@docusaurus/preset-classic";

// This runs in Node.js - Don't use client-side code here (browser APIs, JSX...)

const config: Config = {
  title: "Cyphernetes",
  tagline: "Query Kubernetes relationships from your agent, terminal or browser",
  favicon: "img/cyphernetes.svg",
  headTags: [
    {tagName: "link", attributes: {rel: "preload", href: "/fonts/plex-sans.woff2", as: "font", type: "font/woff2", crossorigin: "anonymous"}},
  ],

  // Set the production url of your site here
  url: "https://docs.cyphernet.es",
  // Set the /<baseUrl>/ pathname under which your site is served
  // For GitHub pages deployment, it is often '/<projectName>/'
  baseUrl: "/",

  // GitHub pages deployment config.
  // If you aren't using GitHub pages, you don't need these.
  organizationName: "avitaltamir", // Usually your GitHub org/user name.
  projectName: "cyphernetes", // Usually your repo name.

  onBrokenLinks: "throw",
  onBrokenMarkdownLinks: "warn",

  // Even if you don't use internationalization, you can use this field to set
  // useful metadata like html lang. For example, if your site is Chinese, you
  // may want to replace "en" with "zh-Hans".
  i18n: {
    defaultLocale: "en",
    locales: ["en"],
  },

  presets: [
    [
      "classic",
      {
        docs: {
          sidebarPath: "./sidebars.ts",
          editUrl: "https://github.com/avitaltamir/cyphernetes/tree/main/docs/",
          breadcrumbs: false,
        },
        blog: false,
        theme: {
          customCss: "./src/css/custom.css",
        },
      } satisfies Preset.Options,
    ],
  ],

  plugins: [
    [
      "docusaurus-plugin-generate-llms-txt",
      {
        outputFile: "llms.txt",
      },
    ],
  ],

  themeConfig: {
    docs: {
      sidebar: {
        hideable: true,
      },
    },
    colorMode: {
      defaultMode: "light",
      respectPrefersColorScheme: false,
    },
    navbar: {
      title: "Cyphernetes",
      logo: {
        alt: "",
        src: "img/cyphernetes.svg",
        srcDark: "img/cyphernetes-dark.svg",
      },
      items: [
        {to: "/docs/mcp", label: "For agents", position: "left"},
        {to: "/playground", label: "Playground", position: "left"},
        {
          to: "/docs/installation",
          label: "Documentation",
        },
        {
          href: "https://github.com/avitaltamir/cyphernetes",
          position: "right",
          label: "GitHub",
          className: "header-github-link",
          "aria-label": "GitHub repository",
        },
      ],
    },
    footer: {
      style: "dark",
      links: [
        {
          title: "Get started",
          items: [
            {label: "Install Cyphernetes", to: "/docs/installation"},
            {label: "Playground", to: "/playground"},
            {label: "Query language", to: "/docs/language"},
          ],
        },
        {
          title: "For agents",
          items: [
            {label: "MCP setup", to: "/docs/mcp"},
            {label: "Snapshots", to: "/docs/offline"},
            {label: "Agent comparison", to: "/docs/mcp#agent-comparison"},
          ],
        },
        {
          title: "Investigate",
          items: [
            {label: "Trace a route", to: "/docs/trace"},
            {label: "Web client", to: "/docs/web-client"},
            {label: "Save a runbook", to: "/docs/web-client/runbooks"},
            {label: "Check a change", to: "/docs/checks"},
          ],
        },
        {
          title: "Community",
          items: [
            {label: "GitHub", href: "https://github.com/AvitalTamir/cyphernetes"},
            {label: "Discussions", href: "https://github.com/AvitalTamir/cyphernetes/discussions"},
            {label: "LinkedIn", href: "https://www.linkedin.com/company/cyphernetes"},
            {label: "team@cyphernet.es", href: "mailto:team@cyphernet.es"},
          ],
        },
      ],
      copyright: `Copyright © ${new Date().getFullYear()} Cyphernetes`,
    },
    prism: {
      theme: prismThemes.github,
      darkTheme: prismThemes.vsDark,
      defaultLanguage: "bash",
    },
  } satisfies Preset.ThemeConfig,
};

export default config;

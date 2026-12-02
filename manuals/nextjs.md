---
name: nextjs
version: "0.1"
status: provisional
description: "Baseline guidance for building with Next.js: routing, server and client boundaries, fetching and caching, Server Actions and route handlers, configuration, Proxy and middleware, errors, and testing."
---

# Next.js Manual

This is portable baseline guidance for building web applications with Next.js. It sets no project layout, hosting vendor, authentication library, ORM, or styling system. See [Manuals](README.md) for adoption and the relationship to canonical requirements.

This manual builds on the [React manual](react.md), named `react` in the catalog. Component composition, state, effects, rendering, generic server/client serialization, accessibility, and UI testing belong there and are not repeated here. Adopting `nextjs` does not adopt `react`; a project that wants both adopts both explicitly.

The baseline assumes Next.js 15 or later, with the App Router as its primary subject. The App Router became stable in Next.js 13.4; the older Pages Router is discussed only when a project uses it. Follow the React and runtime versions supported by the project's Next.js release. Later features and selected earlier milestones name their versions. Next.js and its APIs are named directly; other tools are discussed by category, with no mandatory default.

## Routing

- Give each route a product responsibility. Use the App Router's `page`, `layout`, `loading`, and `error` file conventions deliberately; these are framework entry points, not a reason to impose a folder taxonomy on the rest of the application. Share a layout where its UI should persist between navigations. See [Layouts and Pages](https://nextjs.org/docs/app/getting-started/layouts-and-pages) and the [13.4 release notes](https://nextjs.org/blog/next-13-4).
- Put loading and recovery boundaries at route segments whose content can be revealed or recovered independently. Check direct navigation and client navigation; a route that works only after navigating from another page is incomplete.
- When a project uses the Pages Router, follow its page, API-route, and data-loading contracts instead of copying App Router conventions into it. During incremental migration, keep ownership of each URL clear and check navigation across the two routers.
- Await request APIs such as `cookies()`, `headers()`, and route `params` where their contract is asynchronous. Next.js 15 introduced these asynchronous contracts with temporary synchronous compatibility; Next.js 16 removes that compatibility. See the [15](https://nextjs.org/docs/app/guides/upgrading/version-15) and [16](https://nextjs.org/docs/app/guides/upgrading/version-16) upgrade guides.

## Server and client boundary

The React manual covers the [general component model](react.md#server-components). The Next.js-specific choices are:

- In the App Router, layouts and pages are Server Components by default. Keep data access and non-interactive work there, and place `'use client'` at the smallest practical module boundary that needs interaction or browser APIs. A client entry brings its imports into the client dependency graph. See [Server and Client Components](https://nextjs.org/docs/app/getting-started/server-and-client-components).
- Mark modules containing server-only capabilities with `import 'server-only'` so accidental client imports fail during the build. Pass a deliberately limited data projection to client code rather than an entire database result or session object. See [Data Security](https://nextjs.org/docs/app/guides/data-security).
- Do not treat `'use client'` as meaning a component only renders in the browser: Next.js can prerender Client Components on the server for the initial response. Keep browser-only work out of that server render, following the companion's Effect guidance when synchronization is needed.

## Data fetching and caching

- Choose cacheability, freshness, and invalidation for each read. Distinguish cached data from a prerendered route response and the browser's navigation cache; opting out of one layer does not establish the behavior of all the others.
- For the fetch-based caching model, use explicit choices such as `cache: 'no-store'` for a fresh read or `cache: 'force-cache'` for deliberately shared cached data. Next.js 15 changed server `fetch` and `GET` Route Handlers to be uncached by default. Check whether the route output is prerendered as well as whether fetched data is cached. See the [15 upgrade guide](https://nextjs.org/docs/app/guides/upgrading/version-15).
- When caching a value that changes, decide how its path or tag is revalidated after a mutation and how long stale data is acceptable. Keep user-specific or permission-dependent results out of a shared cache unless the scope and authorization behavior are deliberately accounted for. Test freshness after both mutation and navigation.
- When opting into Cache Components (Next.js 16), follow that model's explicit caching and dynamic boundaries rather than mixing in incompatible route-segment settings from the older model. Adoption is optional; do not assume it is enabled. See [Caching](https://nextjs.org/docs/app/getting-started/caching) and the [16 upgrade guide](https://nextjs.org/docs/app/guides/upgrading/version-16).

## Server Actions and route handlers

- Use Server Actions for UI-triggered mutations when they fit the application's interaction model; they became stable in Next.js 14. Use Route Handlers for an HTTP contract that needs its own methods, status codes, or external callers. See the [14 release notes](https://nextjs.org/blog/next-14) and [Route Handlers](https://nextjs.org/docs/app/api-reference/file-conventions/route).
- Treat both as externally callable boundaries. Validate input, authenticate the caller, and authorize the requested resource operation inside every protected action or handler. A hidden button, route layout, encrypted action identifier, or Proxy check is not that authorization. See [Data Security](https://nextjs.org/docs/app/guides/data-security).
- Keep transport adaptation small and call the existing server behavior directly; a Server Component need not make an HTTP request to its own Route Handler just to reuse data access. For a mutation, return an intentional result and refresh or invalidate affected cached views using the APIs appropriate to the project's version and cache model.

## Configuration and secrets

- Treat `NEXT_PUBLIC_` values as public: Next.js replaces statically referenced values in browser code at build time. Promoting the same built artifact to a new environment does not refresh those inlined values. Keep server credentials out of that namespace and client dependencies. See [Environment Variables](https://nextjs.org/docs/app/guides/environment-variables).
- Validate required server configuration when the application starts, and required build-time values before building. Distinguish a build-time value from one read at request time; test the deployment model actually used rather than assuming every environment variable can change without rebuilding.
- Keep reads of secrets behind the server boundary that uses them. The absence of a `NEXT_PUBLIC_` prefix does not make data safe if it is subsequently returned to a Client Component, action response, or HTTP caller.

## Proxy and middleware

- Use Proxy for narrow request interception such as redirects or rewrites, not as the application's data-access or authorization layer. Next.js 16 renamed and deprecated the middleware convention in favor of `proxy`; projects on the Next.js 15 baseline still use middleware. See [Proxy](https://nextjs.org/docs/app/api-reference/file-conventions/proxy).
- Understand the actual runtime: Proxy uses Node.js in Next.js 16. Middleware's Node.js runtime became stable in 15.5, after experimental support in 15.2; do not assume an earlier Edge runtime supports Node.js APIs. Keep interception fast and its matchers narrow, and check that framework assets and intended public paths are handled correctly.
- Recheck authentication and resource authorization at the server operation that uses protected data. Interception can help navigation, but requests can reach other callable boundaries and those remain responsible for their own checks.

## Errors

- Return expected action or validation failures as intentional values the UI can display; reserve thrown errors for unexpected failures. Keep Next.js control-flow exceptions, such as `redirect()` and `notFound()`, out of broad catch blocks that would turn them into ordinary failures. See [Error Handling](https://nextjs.org/docs/app/getting-started/error-handling).
- In the App Router, use `error` boundaries at suitable segments; an `error` file is a Client Component and does not catch errors from the layout in its own segment. A root-layout failure needs the appropriate outer recovery boundary, such as `global-error`. See [error.js](https://nextjs.org/docs/app/api-reference/file-conventions/error).
- Log unexpected server details on the server, and show a safe fallback or reference to the caller. Production Server Component errors are sanitized before reaching the client; do not undo that protection by returning exception messages, stack traces, secrets, or internal data in your own result objects.

## Testing and validation

The React manual owns [general UI test practices](react.md#testing-and-validation). Add Next.js-specific validation:

- Run `next build`, type checking, and the project's linter in CI. Do not disable build-time type errors to make a build pass, or assume a build replaces all other checks. Use the commands supported by the installed release; Next.js 16 removed `next lint` and no longer runs linting as part of `next build`. See the [16 upgrade guide](https://nextjs.org/docs/app/guides/upgrading/version-16).
- Test server behavior directly and callable boundaries with both permitted and denied requests. Check cache invalidation, runtime configuration, direct route entry, navigation, and segment loading/recovery where those behaviors are used.
- Run critical flows against the built application in a browser. When a component test tool cannot exercise async Server Components or framework boundaries faithfully, cover them through end-to-end tests rather than replacing framework behavior with a mock that proves only itself. Choose tools by category; see [Testing](https://nextjs.org/docs/app/guides/testing).

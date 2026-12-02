---
name: react
version: "0.1"
status: provisional
description: "Baseline guidance for building web interfaces with React: components, state, effects, rendering, loading and errors, conditional Server Components, accessibility, and testing."
---

# React Manual

This is portable baseline guidance for building web interfaces with React. It sets no folder layout and selects no framework, state library, styling system, or data-fetching library. See [Manuals](README.md) for adoption and the relationship to canonical requirements.

This manual builds on the [JavaScript manual](javascript.md) and, when using TypeScript, the [TypeScript manual](typescript.md), named `javascript` and `typescript` in the catalog. General language, async, configuration, external-boundary, type-system, and testing guidance belongs in those companions and is not repeated here. Adopting `react` adopts neither companion; a project that wants them adopts them explicitly.

The baseline assumes React and React DOM 18 or later. Later features name their minimum React version; optional compiler support is described separately. Check support against the versions and rendering environment the project uses. React, React DOM, and their APIs are named directly. Other tools are discussed by category, without a mandatory default. This manual does not cover native applications or framework-specific routing, caching, or deployment.

## Components

- Give a component one UI responsibility, and keep its props a small, deliberate API. Prefer named children or content slots to a growing set of flags that select unrelated behaviors. See [Your First Component](https://react.dev/learn/your-first-component).
- Define components at module scope, rather than inside another component's render. A nested definition creates a new component identity and can reset child state. See [Preserving and Resetting State](https://react.dev/learn/preserving-and-resetting-state).
- Keep reusable interaction logic in a custom Hook when several components need the same behavior. A custom Hook shares logic, not one shared instance of state; lift state or provide it deliberately when instances need the same value.

## State

- Keep only the information needed to represent the UI in state. Compute filtered lists, totals, and other derived values during rendering rather than storing a second value to synchronize. See [Choosing the State Structure](https://react.dev/learn/choosing-the-state-structure).
- Give each piece of state one owner, close to its users. When siblings need it, lift it to their nearest appropriate common owner; use context deliberately for values needed across a subtree, rather than creating competing copies.
- Choose state identity intentionally. A key can reset a form when the edited record changes; changing keys unintentionally discards state and focus. When an update depends on the previous state, use the setter's updater form rather than a value captured by an earlier render.

## Effects

- Use an Effect to synchronize with an external system. Compute render data during rendering and perform a user's requested action in its event handler. See [You Might Not Need an Effect](https://react.dev/learn/you-might-not-need-an-effect).
- For an Effect that subscribes, starts a timer, or opens a connection, return cleanup that undoes that setup. For an Effect that loads data, cancel or ignore obsolete work so an earlier response cannot overwrite a later selection. Include every reactive dependency instead of suppressing dependency diagnostics. See [useEffect](https://react.dev/reference/react/useEffect).
- Keep setup and cleanup safe when repeated. Under Strict Mode, React 18 adds an extra development-only setup/cleanup cycle for Effects; use it to reveal missing cleanup, rather than hiding it with a once-only flag. Effects with nothing to undo need no artificial cleanup. See the [React 18 release notes](https://react.dev/blog/2022/03/29/react-v18).
- Call Hooks such as `useState` and `useEffect` at the top level of a function component or custom Hook, before early returns. Do not call them conditionally or from event handlers. See [Rules of Hooks](https://react.dev/reference/rules/rules-of-hooks).

## Rendering

- Keep render pure: calculate JSX from props, state, and context, without starting requests or changing external state. React can run a render more than once or discard its result. Handle side effects at the appropriate event or Effect boundary.
- Use stable keys from data identity for lists that can change order or membership. Avoid array indices for such lists and never generate a random key during rendering. Keys describe sibling identity; they are not an ordinary prop passed to the child.
- Measure a slow interaction before adding `memo`, `useMemo`, or `useCallback`. Memoization is an optimization, not a correctness guarantee; fix unnecessary updates or expensive work before adding caches. See [memo](https://react.dev/reference/react/memo).
- When adopting React Compiler, use its documented target and runtime compatibility settings. It supports React 17, 18, and 19; React 17 and 18 need the compatibility runtime. Its automatic memoization can reduce manual caches, but does not excuse impure rendering. See [Compiler target compatibility](https://react.dev/reference/react-compiler/target). Compiler adoption is optional.

## Data loading and errors

- Keep loading orchestration behind an existing data hook, provider, or framework boundary rather than scattering independent requests across presentation components. Render loading, empty, success, and failure states deliberately, and keep a retry path where retry is meaningful.
- When using Suspense, use a supported source that actually suspends, such as lazy component loading or a compatible framework's data integration. A fetch started in an Effect or event handler does not activate Suspense. React 18 adds streaming server rendering with Suspense; choose advice appropriate to the renderer. See [Suspense](https://react.dev/reference/react/Suspense) and the [React 18 release notes](https://react.dev/blog/2022/03/29/react-v18).
- Place error boundaries around UI regions that can recover independently. They catch rendering failures in descendant components, not ordinary event-handler errors or arbitrary asynchronous failures; reflect those failures explicitly in the owning UI state. See [Error Boundaries](https://react.dev/reference/react/Component#catching-rendering-errors-with-an-error-boundary).
- When using React 19 Actions for mutations or forms, represent pending and expected-error results in the UI and guard against duplicate submission where needed. Actions are not a requirement for applications on the React 18 baseline. See the [React 19 release notes](https://react.dev/blog/2024/12/05/react-19).

## Server Components

- When a framework supports Server Components, choose server and client responsibilities deliberately. Server Components are stable in React 19; the underlying framework/bundler integration APIs do not follow semantic versioning across React 19 minor releases. Use the framework's supported version combination. See [Server Components](https://react.dev/reference/rsc/server-components).
- When using that model, mark client module boundaries deliberately, and keep server-only data and capabilities out of client dependencies. Props sent from server code to Client Components need React-supported serialization, which is broader than JSON; do not assume arbitrary functions or class instances can cross the boundary. Server Function references are a supported exception to ordinary function serialization. See ['use client'](https://react.dev/reference/rsc/use-client).
- Keep interaction state and client-only APIs in Client Components. Do not infer from the name that every Server Component needs a request-time server: supported frameworks can also execute them at build time. Leave routing and framework-specific data/cache behavior to the framework's guidance.

## Accessibility

- Render semantic HTML through components: real buttons for actions, links for navigation, and inputs with associated labels. Preserve native keyboard behavior and focus indication when wrapping controls. See [React DOM input guidance](https://react.dev/reference/react-dom/components/input).
- When a reusable control needs IDs for labels or descriptions, `useId` (React 18) avoids collisions between instances and supports matching server/client IDs. Do not use it for list keys; those come from the data. See [useId](https://react.dev/reference/react/useId).
- Keep focus deliberate when opening or closing a dialog, removing the focused item, or replacing a loading region. Expose validation and loading status accessibly, and test custom interactions with the keyboard as well as a pointer. A reusable component should preserve these behaviors for every caller.

## Testing and validation

- Test the rendered interface through user-observable roles, names, input, and results, rather than inspecting component state or implementation details. Use a DOM-oriented component test tool and an end-to-end tool where a real browser is necessary; neither category implies a default package.
- Await interaction and rendering work using the test tool's React-aware helpers so assertions see committed updates. See [act](https://react.dev/reference/react/act). Cover loading, empty and failure states, retries, state preservation/reset, and cleanup for the interactions a component actually supports.
- Run linting for Hook call order and Effect dependencies locally and in CI. When TypeScript is used, follow its companion's type-checking guidance rather than treating JSX transpilation as validation. Keep browser tests for critical flows, keyboard/focus behavior, and framework-dependent server/client integration when present.

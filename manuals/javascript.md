---
name: javascript
version: "0.1"
status: provisional
description: "Baseline guidance for designing and building software in JavaScript: modules and boundaries, dependencies and packages, entry points, errors, async and cancellation, seams and composition, data and state, configuration, external boundaries, and testing."
---

# JavaScript Manual

This is the Garage-maintained baseline guidance for designing and building software in JavaScript. It is portable: it describes practice for any JavaScript project, not the choices of a particular project. A project adopts it through its own profile and records its deltas there. See [Manuals](README.md) for what adoption means, and for this guidance's relationship to canonical requirements.

This baseline is deliberately narrow. It covers the language, the platform built-ins, and the general engineering decisions most JavaScript projects make early and most often. It sets no folder layout, and gives no framework, bundler, or type-checker guidance. Choose modules from the capabilities a project actually has.

JavaScript runs in more than one environment. Guidance that applies only to a server runtime is marked "When code runs on Node.js", and guidance that applies only to a page is marked "When code runs in the browser". The rest applies to both.

The guidance assumes ECMAScript 2017 or later, which brings `async` and `await`. Where a practice depends on a later edition or on a runtime version, the minimum is named: the ECMAScript edition, the Node.js release, and, for browser APIs, the first browser releases that support it fully. Check those against the runtimes and browsers the project actually supports. The language and its built-ins, browser platform APIs, Node.js and its built-in modules (such as `node:test` and `node:fs`), `package.json`, and the `npm` bundled with Node.js are named directly. Other tools are described by category. An example of one is a common choice, not a default.

## Modules and boundaries

- Write ES modules (`import` and `export`). When code runs on Node.js, mark a package's `.js` files as ES modules with `"type": "module"` in `package.json`, or use the `.mjs` extension, rather than relying on Node.js to detect module syntax (on by default from 20.19 and 22.7). Node.js loads ES modules without a flag from 12.17 and 13.2, and marks them stable from 12.22, 14.17, and 15.3.
- Organize modules by responsibility, not by technical kind. Avoid modules such as `utils`, `helpers`, or `common`, which collect unrelated code.
- Add a directory or package when a capability needs a boundary of its own. Don't add one in anticipation of future capabilities. A module is often enough.
- Keep each module's export surface to what callers need. Prefer named exports, which keep a name the same at every import site. When the code is a package, declare its public entry points in the `exports` field of `package.json` (Node.js 12.7), so callers can't reach into private files.
- Importing a module shouldn't do work. Keep network calls, file writes, configuration loading, timers, and global listeners out of module top level, and run them from an entry point.
- When code runs on Node.js, import built-in modules with the `node:` prefix (`import { readFile } from 'node:fs/promises'`), which can't be shadowed by a package of the same name. `import` accepts it from Node.js 12.20 and 14.13.1, and `require` from 14.18 and 16.0.

## Dependencies and packages

- Prefer the language and the platform. Add a package when it provides a capability the project needs and the built-ins don't reasonably cover. Record why a significant dependency was chosen.
- Use one package manager per project, and commit the lock file it produces. Install from the lock file in continuous integration and deployment, for example with `npm ci`, so the installed set is the reviewed one. npm ships with Node.js; pnpm and Yarn are common alternatives.
- When code runs on Node.js, declare the supported Node.js versions in the `engines` field of `package.json`. npm treats it as advisory unless `engine-strict` is set, so check the supported versions in continuous integration as well.
- Keep development tools, such as test runners, linters, formatters, and bundlers, in `devDependencies`, apart from runtime dependencies.
- Treat every dependency, including each transitive one, as code that runs with the project's authority. Review what a new dependency brings in, and keep the set small.
- Install scripts run arbitrary code at install time. Where the package manager allows it, disable them by default and allow them only for the packages that need them.
- Run the package manager's audit, or an equivalent scanner, on the lock file, and update dependencies deliberately rather than all at once without review.

## Entry points

- Keep the entry point thin. A `main` function takes its arguments, environment, and output streams as parameters, runs the behavior, and returns an exit code. The entry module only calls it.
- Keep argument parsing, help text, and output formatting separate from the behavior a command invokes. The behavior should be callable and testable without parsing arguments. When code runs on Node.js, `util.parseArgs` parses arguments without a dependency. It is available from Node.js 16.17 and 18.3, and stable from 20.
- Write output to streams that are passed in, rather than to `process.stdout`, `process.stderr`, or `console` from behavior code, so tests can capture it.
- When there is a process, report failure through a non-zero exit code and one clear message on standard error. Set `process.exitCode` and let the process finish, rather than calling `process.exit()`, which can cut off pending output. Don't let a stack trace stand in for a message a user can act on.
- When code runs in the browser, the entry point is the module a page loads. Start behavior from it, not from inline scripts scattered through the markup, and report failure in the page as well as to the console.

## Errors

- Throw `Error` objects, or instances of a subclass, never strings or plain objects. Only an `Error` carries a stack trace, and callers expect one.
- When translating an error, keep the original as its cause: `throw new Error('reading settings failed', { cause: err })`. The `cause` option is in ECMAScript 2022, Node.js 16.9, Chrome 93, Firefox 91, and Safari 15.
- Define an `Error` subclass, or set a `code` property, only where a caller branches on it. Never branch on an error's message.
- Catch broadly only at a boundary, such as the entry point, a request handler, or an event handler, where the failure is reported. Elsewhere, catch only what you can handle, and rethrow the rest.
- Handle each failure once. Either handle it or let it propagate. Logging it and also rethrowing it reports the same failure twice.
- Never swallow a rejection. An empty `catch`, or a `.catch(() => {})`, hides failures. When code runs on Node.js, an unhandled rejection ends the process by default from Node.js 15. Treat one as a defect, not as noise.
- Release resources in `finally`, rather than with cleanup code an error can skip.
- Write messages for the person who will read them. Name the thing that failed and, where it helps, what to do next.

## Async and cancellation

- Write asynchronous code with `async` and `await`. Await or return every promise you start. A floating promise, one nobody awaits, loses its errors and its completion.
- Run independent work concurrently with `Promise.all`, which rejects as soon as one fails, or `Promise.allSettled` (ECMAScript 2020) when every outcome is needed. Don't start work in a loop without a bound: limit concurrency deliberately for network calls, file handles, and child processes.
- Accept an `AbortSignal` in operations that wait or call an external system, usually as a `signal` option, and pass it on to the APIs they call, such as `fetch`, timers, streams, and child processes. Create signals with an `AbortController`. Node.js has it as a global from 14.17 and 15.0, stable from 15.4.
- Bound waits with `AbortSignal.timeout(ms)`, available from Node.js 17.3 and 16.14, Chrome 124, Firefox 100, and Safari 16. Combine a caller's signal with a timeout using `AbortSignal.any`, available from Node.js 20.3 and 18.17, Chrome 116, Firefox 124, and Safari 17.4.
- Honor cancellation. Long-running work should check `signal.aborted`, or listen for the `abort` event, and stop promptly with the signal's `reason`. Remove listeners you add when the work finishes.
- An operation that can't wait doesn't need to be async. Make it async when it gains I/O.

## Seams and composition

- Pass dependencies in as parameters, constructor arguments, or options, rather than importing them where they are used and patching modules or globals in tests.
- Prefer a function parameter when only one operation needs to be substituted, such as a clock, a random source, or a fetch function.
- Group several related operations into a small object only where a consumer needs to substitute them together. Keep it to the operations that consumer uses. Don't write a class hierarchy in anticipation of a second implementation.
- Compose behavior from functions and plain objects. Use a class where an object owns state and behavior together, not as a default container.
- Wire dependencies together at the entry point, so the rest of the code receives what it needs and creates none of it.

## Data and state

- Compare with `===` and `!==`. Loose equality applies conversions that are hard to predict.
- Don't mutate arguments or shared state. Return a new value. The array methods `toSorted`, `toReversed`, `toSpliced`, and `with` (ECMAScript 2023, Node.js 20, Chrome 110, Firefox 115, Safari 16) return copies where `sort`, `reverse`, and `splice` change the array in place.
- Copy deliberately, and know which kind of copy you make. Spread syntax copies one level. `structuredClone` copies deeply, but it can't copy functions and doesn't keep class prototypes. It is available from Node.js 17, Chrome 98, Firefox 94, and Safari 15.4.
- Use `Object.freeze` for values that must not change, remembering that it is shallow.
- Use `Map` and `Set` for keyed collections and membership, rather than plain objects whose keys can collide with inherited properties.
- Mark absence consistently, with `undefined` or `null` by the project's convention, and handle it explicitly. Optional chaining (`?.`) and nullish coalescing (`??`) (ECMAScript 2020, Node.js 14) handle it without treating `0` or `''` as absent.
- Parse and validate data where it enters: from files, the network, storage, the environment, and the page. Inside, work with values whose shape is already known. Don't pass raw parsed JSON through many layers.

## Configuration

- Read configuration once, at startup, into a validated object, and pass it to the code that needs it. Report an invalid value with its source and the expected form. Don't read `process.env` throughout the code, and don't fail later at the point of use.
- Give persisted configuration and data formats a schema version from their first release, so their layout can change deliberately later.
- Record only values with an established purpose. Unused keys become implied commitments.
- Never overwrite a user's existing configuration silently. Make replacement an explicit choice, and write it safely, as described under [External boundaries](#external-boundaries).
- Keep secrets out of committed files. When code runs on Node.js, supply them from the environment or a secret store. `--env-file` loads a local environment file from Node.js 20.6, for development; keep that file out of version control.
- When code runs in the browser, everything shipped to the page is public, including values a build step inlines. Never put a secret in browser code, configuration, or a bundle. Keep it on a server, and give the page only what a user may see.

## External boundaries

- Isolate each external system, such as the network, the filesystem, child processes, storage, and the clock, behind a boundary owned by the code that needs it. Keep its details out of core behavior.
- Set a timeout on every network call, for example by passing `AbortSignal.timeout` to `fetch`. A request without one can wait indefinitely. When code runs on Node.js, `fetch` is a global without a flag from Node.js 18, stable from 21.
- Check the status of every response. `fetch` rejects only on network failure, not on an error status.
- Treat input from an external system as untrusted until validated, including request bodies, files, paths, URLs, and responses.
- Never pass input to `eval`, `new Function`, or a string argument to `setTimeout` or `setInterval`. They run it as code.
- When code runs on Node.js, start child processes with an argument list and without a shell, using `execFile` or `spawn` with the default `shell: false`. Never build a shell command string from input. Check the exit status.
- When code runs on Node.js, resolve a path built from input against its base directory, and check that the result stays inside it before using it. To replace a file that must stay intact, write a temporary file in the same directory, then rename it over the original.
- When code runs in the browser, never put untrusted text into an HTML sink, such as `innerHTML`, `outerHTML`, `insertAdjacentHTML`, or `document.write`. Set text with `textContent`, and build elements with DOM methods. Pass HTML from an untrusted source through a sanitizer, and consider a Content Security Policy as a second line of defense.
- Isolate runtime-specific behavior, Node.js or browser, behind one boundary, and express the behavior for each supported runtime.

## Testing and validation

- Use one test runner per project. When code runs on Node.js, `node:test` ships with Node.js and is stable from Node.js 20. Vitest and Jest are common alternatives, and the choice is the project's.
- Test behavior that users and callers observe, such as return values, output, files written, exit codes, rejected promises, and DOM changes, rather than internal implementation details.
- Test failure paths, not only the nominal path, including rejections, timeouts, and cancellation. Inject the failure through a seam the code already has, such as a parameter, an option, or a function.
- Await every promise a test starts, or the test can pass before its assertions run.
- Keep tests independent of the developer's environment and of one another. Give filesystem tests their own temporary directory, and don't depend on the current time, time zone, locale, network, or environment variables. Control the clock through a seam or the runner's fake timers.
- Use table-driven tests where cases share structure, and name each case for the behavior it checks.
- Run a formatter, a linter, and the tests on every change. Prettier and ESLint are examples, not defaults. Run the tests on each Node.js version the project supports and, for browser code, in the browsers it supports.
- Run the same checks in continuous integration that contributors run locally.

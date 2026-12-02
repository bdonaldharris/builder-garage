---
name: aspnetcore
version: "0.1"
status: provisional
description: "Baseline guidance for building web applications and HTTP APIs with ASP.NET Core: hosting and composition, dependency-injection lifetimes, configuration, middleware, errors, security, outbound calls, observability, and testing."
---

# ASP.NET Core Manual

This is the Garage-maintained baseline guidance for building web applications and HTTP APIs with ASP.NET Core. It is portable: it describes practice for any ASP.NET Core project, not the choices of a particular project. A project adopts it through its own profile and records its deltas there. See [Manuals](README.md) for what adoption means, and for this guidance's relationship to canonical requirements.

This manual builds on the [C# / .NET manual](dotnet.md), and covers only what is specific to ASP.NET Core. Language, runtime, and general engineering guidance, such as project boundaries, entry points, exceptions, async and cancellation, composition, configuration, external boundaries, and testing, is in that manual and is not repeated here. Adopting this manual does not adopt that one. A project that wants both adopts both.

This baseline is deliberately narrow. It covers the decisions most ASP.NET Core web applications and HTTP APIs make early and most often. It sets no solution or folder layout, and gives no guidance on Blazor, Razor Pages UI, SignalR, or gRPC.

Where a practice depends on an ASP.NET Core or .NET version, the minimum version is named. ASP.NET Core and its built-in libraries, such as the generic host, minimal APIs, controllers, middleware, the options pattern, `IHttpClientFactory`, ProblemDetails, health checks, built-in OpenAPI support, and `WebApplicationFactory`, are named directly. Other tools are described by category. An example of one is a common choice, not a default.

## Hosting and composition

- Use `WebApplicationBuilder` to register services and read configuration, and the `WebApplication` it builds to define middleware and endpoints (ASP.NET Core 6). Register every service before `Build()`, and configure the request pipeline after it. Keeping that composition in one place, and keeping `Program.cs` thin, is covered by [Interfaces and composition](dotnet.md#interfaces-and-composition) and [Entry points](dotnet.md#entry-points).
- Choose minimal APIs (ASP.NET Core 6) or controllers deliberately, and record the choice. Minimal APIs suit most HTTP APIs. Controllers suit a project that needs what they provide out of the box, such as model-binding extensibility, application parts, or the application model. Don't mix the two in one application without a reason.
- Keep endpoints thin. An endpoint binds the request, calls behavior that does not depend on ASP.NET Core, and maps the outcome to an HTTP response. Don't pass `HttpContext`, `HttpRequest`, or result types into that behavior.
- When endpoints share a route prefix, metadata, filters, or authorization, group them with `MapGroup` (ASP.NET Core 7), and register each group from one method per feature area rather than listing every route in `Program.cs`.
- In minimal APIs, return `TypedResults` (ASP.NET Core 7) rather than untyped results, so that response types are visible to the compiler, to tests, and to the generated API description.
- When a project publishes an API description, generate it with the built-in OpenAPI support in `Microsoft.AspNetCore.OpenApi`, through `AddOpenApi` and `MapOpenApi` (ASP.NET Core 9). Third-party OpenAPI generators are an alternative, not a default. Decide deliberately whether the document is served outside development.

## Dependency-injection lifetimes

- Choose each service's lifetime from the state it holds. Singleton suits stateless or thread-safe shared services. Scoped suits per-request state, such as a unit of work or a data-access context. Transient suits lightweight services with no shared state. Don't give every registration the same lifetime by habit.
- A service must not depend on a service with a shorter lifetime. A singleton that holds a scoped service, a captive dependency, keeps it alive across requests and shares its state between them. When a singleton needs scoped work, such as a hosted background service, create a scope with `IServiceScopeFactory` for each unit of work and dispose it afterwards.
- Keep scope validation on. The default hosts validate scopes in the `Development` environment, which rejects scoped services resolved from the root provider or injected into singletons. When tests or local runs use another environment, enable `ValidateScopes` there too, through `UseDefaultServiceProvider`.
- Don't resolve services from `HttpContext.RequestServices` or an `IServiceProvider` in endpoint or behavior code. Take them as endpoint parameters or constructor parameters, so that dependencies stay visible.
- Conventional middleware is constructed once for the application's lifetime. Take scoped services as parameters of its `InvokeAsync` method, not of its constructor.

## Configuration

This section adds to [Configuration](dotnet.md#configuration) in the C# / .NET manual, which covers validating at startup and keeping secrets out of committed files.

- Bind each settings section to an options class with the options pattern, and inject `IOptions<T>`, `IOptionsSnapshot<T>`, or `IOptionsMonitor<T>`. Choose `IOptions<T>` when values are fixed for the life of the process, and one of the others only when a value must change while the application runs. Don't read `IConfiguration` by key from behavior code.
- `IOptionsSnapshot<T>` is scoped, so a singleton can't depend on it. A singleton that needs changing values uses `IOptionsMonitor<T>`.
- Validate options when they are registered, with `ValidateDataAnnotations`, a `Validate` delegate, or an `IValidateOptions<T>` implementation, and add `ValidateOnStart` (ASP.NET Core 6) so that invalid settings stop the application at startup rather than at first use.
- Put defaults shared by every environment in `appsettings.json`, and only genuine differences in `appsettings.{Environment}.json`. Keep to the environments a project actually runs. A deployed application whose environment isn't set runs as `Production`, so don't rely on development settings being absent.
- In development, keep secrets in user secrets, managed with `dotnet user-secrets`. `WebApplication.CreateBuilder` loads them only in the `Development` environment. User secrets are stored unencrypted in the user profile and are for development only. Deployed environments supply secrets from environment variables or a secret store.

## Middleware

- Configure the request pipeline in one place, in the order requests should pass through it. Middleware runs in the order it is added for requests, and in reverse for responses, and that order matters for security and correctness.
- Start from the built-in order in Microsoft's [middleware order guidance](https://learn.microsoft.com/aspnet/core/fundamentals/middleware/#middleware-order): exception handling and HSTS first, then HTTPS redirection, static files, routing, CORS, authentication, and authorization, then custom middleware and endpoints. Record why when a project departs from it.
- `WebApplication` adds routing middleware implicitly when the application doesn't (ASP.NET Core 6), and authentication and authorization middleware when their services are registered and the application doesn't (ASP.NET Core 7). When order matters, for example because CORS must run before authentication and authorization, call them explicitly so that the order is visible.
- Branch the pipeline by environment only for what genuinely differs between environments, such as the developer exception page and HSTS.
- Write middleware for concerns that apply across the application. For behavior that applies to one endpoint or group, use an endpoint filter (ASP.NET Core 7) or a controller filter instead.
- When middleware short-circuits a request, have it write a complete response, with a status code and, for an error, a ProblemDetails body, rather than an empty one.

## Errors

This section adds to [Errors and exceptions](dotnet.md#errors-and-exceptions) in the C# / .NET manual.

- Handle unhandled exceptions in one place, with the exception handler middleware (`UseExceptionHandler`) early in the pipeline, and register `AddProblemDetails` (ASP.NET Core 7) so that error responses use the ProblemDetails format. Add `UseStatusCodePages` so that bodiless error responses, such as a 404, carry one too.
- Map known exception types to status codes with `IExceptionHandler` implementations (ASP.NET Core 8), registered with `AddExceptionHandler`. A handler that reports an exception as handled writes the complete response, including its status code.
- Return expected failures, such as not found, conflict, or invalid input, as results from the endpoint, for example `TypedResults.Problem` or `TypedResults.ValidationProblem` (ASP.NET Core 7), rather than throwing for them. Keep HTTP status codes at the endpoint. Core behavior reports failure in its own terms.
- Validate input at the endpoint and return validation failures as a validation problem response. Controllers marked `[ApiController]` (ASP.NET Core 2.1) reject invalid models automatically. Minimal APIs validate with `AddValidation` (ASP.NET Core 10). On earlier versions, validate minimal-API input explicitly, for example in an endpoint filter.
- Never return stack traces, exception messages, or internal identifiers in production responses. The developer exception page is enabled by default only in the `Development` environment (ASP.NET Core 6, with `WebApplication`). Keep it there. Log the details, and give the caller an identifier it can report, such as the request's trace identifier.

## Security

- Require authorization by default. Set a fallback policy that requires an authenticated user (`AuthorizationOptions.FallbackPolicy`, ASP.NET Core 3.0), and mark the endpoints that are deliberately public with `AllowAnonymous`. The fallback policy applies only to requests the authorization middleware processes, so place resources that must be protected after it.
- Express authorization rules as named policies registered in the host, and apply them to endpoints or groups with `RequireAuthorization`, rather than checking roles or claims inside endpoint code. When a decision depends on the resource, such as whether the caller owns a record, call `IAuthorizationService` where the resource is loaded.
- Choose the authentication scheme from the clients an application serves: cookies for a browser interface on the same site, bearer tokens for APIs that other services or clients call. Use the built-in authentication handlers or an established identity provider rather than a custom token or password scheme.
- Outside development, redirect HTTP to HTTPS with `UseHttpsRedirection` and send HSTS with `UseHsts` (both ASP.NET Core 2.1). An API that receives sensitive data shouldn't rely on redirection: either don't listen on HTTP, or reject HTTP requests. When a reverse proxy terminates TLS, decide whether the proxy or the application redirects and sends HSTS.
- Configure CORS with named policies that list the origins, methods, and headers each group of endpoints needs. Never allow any origin together with credentials. Don't enable CORS for an API that only same-origin or non-browser clients call.
- When an application accepts form posts authenticated by cookies, validate antiforgery tokens: with the antiforgery filters for controllers, or with `UseAntiforgery` (ASP.NET Core 8) for minimal APIs that bind forms. Endpoints that authenticate only with bearer tokens don't need antiforgery tokens.

## Outbound calls

This section adds to [External boundaries](dotnet.md#external-boundaries) in the C# / .NET manual, which covers timeouts, `HttpClient` reuse, and `IHttpClientFactory`.

- Register each external HTTP dependency as a named or typed client with `AddHttpClient` in the composition root, and configure its base address, default headers, and timeout in that registration. Prefer a typed client that exposes the operations the application needs, behind an interface its consumer defines, over raw `HttpClient` calls in behavior code.
- Typed clients are registered as transient. Don't hold one in a singleton, which is a captive dependency as described under [Dependency-injection lifetimes](#dependency-injection-lifetimes).
- Put cross-cutting outbound behavior, such as attaching credentials or correlation headers, in a delegating handler added to the client. Register delegating handlers as transient.
- Add resilience as a handler on the client, not as retry loops in calling code. The `Microsoft.Extensions.Http.Resilience` package (.NET 8) provides a standard resilience handler, `AddStandardResilienceHandler`. It and other Polly-based libraries are examples, not defaults.
- Choose retry, timeout, and circuit-breaker settings from the dependency's behavior. Retry only requests that are safe to repeat, and keep the total time of all attempts within the caller's own deadline.
- Pass the request's cancellation token to outbound calls, so that work stops when the client disconnects. Minimal-API and controller actions receive it when they take a `CancellationToken` parameter.

## Observability

- Log through `ILogger<T>` with message templates and named placeholders, not interpolated strings, so that log entries stay structured. When a project sends logs elsewhere, structured-logging libraries, such as Serilog, and telemetry exporters, such as OpenTelemetry's, are common choices, not defaults. Keep application code dependent only on `ILogger`.
- Set log levels per category in configuration, in the `Logging` section, rather than in code, so that they can differ by environment.
- Never log secrets, tokens, credentials, or personal data, and don't log whole request or response bodies or headers by default. When request logging is enabled, choose the fields it records.
- Correlate log entries for one request through the trace context ASP.NET Core flows with each request, and include the trace identifier in error responses as described under [Errors](#errors). When a project exports traces and metrics, use the trace context rather than a custom correlation scheme.
- Expose health checks with `AddHealthChecks` and `MapHealthChecks` (ASP.NET Core 3.0). When the platform probes both, separate liveness, whether the process can serve requests, from readiness, whether its dependencies are available, for example with tags.
- Keep health checks cheap, and decide who may reach them. Don't expose dependency details in a publicly reachable health response.

## Testing and validation

This section adds to [Testing and validation](dotnet.md#testing-and-validation) in the C# / .NET manual.

- Test the HTTP surface with in-memory integration tests through `WebApplicationFactory<TEntryPoint>`, from the `Microsoft.AspNetCore.Mvc.Testing` package (ASP.NET Core 2.1). It runs the application's real host, configuration, middleware, and endpoints in the test process.
- Substitute external dependencies at the composition root, with `ConfigureTestServices` inside `WithWebHostBuilder`, replacing registrations rather than adding test-only branches to production code.
- Test error responses: the status code and ProblemDetails body for not-found, invalid input, and an unhandled exception, and that no internal detail appears when the environment is not `Development`.
- Test authorization: an anonymous request to a protected endpoint is rejected, an authenticated request without the required policy is forbidden, and the endpoints meant to be public are reachable. Authenticate test requests with a test authentication handler registered in `ConfigureTestServices`, not with real credentials.
- Test behavior below the endpoints without the host, which thin endpoints make possible. Use `WebApplicationFactory` for wiring, the pipeline, and the HTTP contract.
- When a project publishes an OpenAPI document, check it in continuous integration, for example by comparing the generated document with a committed copy, so that contract changes are deliberate.

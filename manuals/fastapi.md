---
name: fastapi
version: "0.1"
status: provisional
description: "Baseline guidance for building HTTP APIs with FastAPI: application structure, models as contracts, dependencies, sync and async, lifespan and resources, errors, security, configuration, and testing."
---

# FastAPI Manual

This is the Garage-maintained baseline guidance for building HTTP APIs with FastAPI. It is portable: it describes practice for any FastAPI application, not the choices of a particular project. A project adopts it through its own profile and records its deltas there. See [Manuals](README.md) for what adoption means, and for this guidance's relationship to canonical requirements.

This manual builds on the [Python manual](python.md). It covers only what is specific to FastAPI, and does not repeat the Python manual's guidance on modules, types, exceptions, concurrency, configuration, external boundaries, or testing. Adopting this manual does not adopt the Python manual. A project that wants both adopts both.

This baseline is deliberately narrow. It covers the decisions most FastAPI applications make early and most often. It sets no folder layout, and recommends no particular database layer, ASGI server, or deployment platform. Choose routers and modules from the capabilities an application actually has.

Where a practice depends on a FastAPI, Starlette, or Pydantic version, the minimum version is named. It assumes Pydantic v2, which FastAPI supports from 0.100.0 and requires from 0.126.0. FastAPI and the libraries it is built on, Starlette and Pydantic, are named directly, along with their parts, such as `Depends`, `APIRouter`, the lifespan handler, and `TestClient`. Other tools are described by category. An example of one is a common choice, not a default.

## Application structure

- Group path operations into `APIRouter` instances by responsibility, such as one router per resource or capability, and assemble them with `include_router`. Don't group them by HTTP method or by technical kind.
- Keep path operation functions thin. A path operation reads the request through its parameters and dependencies, calls behavior, and shapes the response. Put the behavior in functions or classes that can be called and tested without FastAPI, a request, or a running server.
- Create the application in one place, such as an application factory or a single module that builds the `FastAPI` instance, adds routers, middleware, and exception handlers, and sets the lifespan handler. Other modules shouldn't import the application object to register routes on it.
- Set shared prefixes, tags, and dependencies on the router or in `include_router`, rather than repeating them on every path operation.
- Give each path operation a stable, explicit `operation_id` when clients are generated from the OpenAPI schema, so that renaming a Python function doesn't rename a client method.

## Models as contracts

- Declare request bodies, parameters, and responses with Pydantic models. FastAPI validates input against them, and builds the OpenAPI schema from them.
- Use separate models for input and output when they differ. A creation model shouldn't carry server-assigned fields, such as an identifier or a timestamp, and an output model shouldn't carry write-only fields, such as a password.
- Declare every response's shape, with a return type annotation (0.89.0) or `response_model`. FastAPI validates the returned value and filters it to the declared fields. When both are given, `response_model` wins.
- Never return a persistence object, such as an ORM entity, directly. Convert it to an output model, for example with `model_validate` and `from_attributes=True` (Pydantic 2.0, formerly `orm_mode`). New columns then don't reach clients by accident.
- Treat the OpenAPI schema as a published contract. Change it deliberately, keep changes backward compatible for existing clients, and check it for unintended changes, for example by comparing the generated schema with a committed copy.
- Constrain fields where the contract has limits, such as lengths, ranges, patterns, and enumerations, so that invalid input is rejected at the boundary and the limits appear in the schema.
- Decide whether unknown fields are rejected, and declare it on the model, for example with `ConfigDict(extra="forbid")`. Don't leave the choice to each handler.

## Dependencies

- Use `Depends` for what a path operation needs from its request context: request-scoped resources, such as a database session, the current user, authorization checks, and shared parameters, such as pagination.
- Declare dependencies with `Annotated` (0.95.0), and name a reused one as a type alias, such as `CurrentUser = Annotated[User, Depends(get_current_user)]`. The function's own defaults then stay those of an ordinary Python function.
- Use a dependency with `yield` for a resource that needs cleanup, such as a session or a transaction. Since 0.118.0, the code after `yield` runs after the response is sent. When the resource must be released before the response is sent, declare the dependency with `Depends(..., scope="function")` (0.121.0).
- Keep dependencies small and composable. A dependency may depend on others, and FastAPI calls each one at most once per request by default.
- Don't hide behavior a reader needs to know in a dependency, such as a write to storage. A dependency provides context and enforces preconditions. The path operation does the work.
- Substitute dependencies in tests through `app.dependency_overrides`, not by patching modules. A dependency that a test cannot override is a sign that a resource is being reached some other way.

## Sync and async

The Python manual covers concurrency and `asyncio` in general. See [Concurrency, async, and cancellation](python.md#concurrency-async-and-cancellation). What is specific to FastAPI:

- FastAPI calls an `async def` path operation or dependency on the event loop, and runs a `def` one in a thread pool. Choose per function, by what it calls.
- Declare a path operation or dependency `async def` only when everything it awaits is non-blocking, such as an async HTTP client or an async database driver. One blocking call in an `async def` function stalls every request the process is serving.
- Declare it `def` when it calls blocking code, such as a synchronous database driver or file access, and let FastAPI run it in the thread pool. From `async def` code, offload a blocking call explicitly, for example with Starlette's `run_in_threadpool`.
- Remember that the thread pool is bounded. Long blocking calls in `def` path operations can exhaust it and delay unrelated requests.
- Don't use background tasks for work that must not be lost, or that runs for long. They run in the same process after the response, and end with it. When work must survive a restart, hand it to a job queue or a similar system.

## Lifespan and resources

- Create long-lived resources, such as HTTP clients, connection pools, and loaded models, in the lifespan handler, an async context manager passed as `FastAPI(lifespan=...)` (0.93.0). Close them after its `yield`.
- Don't open connections or clients at module import time, and don't create a client per request when one can be shared.
- Make lifespan resources available to the rest of the application through dependencies, for example by yielding them as lifespan state (0.94.0) and reading `request.state` in a dependency. Path operations then receive them as parameters, and tests can override them.
- Use the lifespan handler, not the deprecated `startup` and `shutdown` events. When a lifespan handler is given, those event handlers are not called.
- Remember that a mounted sub-application's lifespan is not run. Only the main application's is.
- When startup can fail, such as when a required service is unreachable, fail during startup with a clear message, rather than on the first request.

## Errors

The Python manual covers exceptions in general. See [Errors and exceptions](python.md#errors-and-exceptions). What is specific to FastAPI:

- Raise `HTTPException` only in code that already knows about HTTP: path operations and dependencies. Behavior called from them raises domain exceptions, which know nothing of status codes.
- Map domain exceptions to responses in one place, with exception handlers registered through `app.exception_handler` or `exception_handlers`. Map each exception type to one status code.
- Give every error response one consistent shape, including validation errors and errors raised by the framework. Register handlers for `RequestValidationError` and for Starlette's `HTTPException`, which also catches FastAPI's, when the default shapes differ from the application's.
- Never put internal details in an error response, such as tracebacks, SQL, file paths, configuration values, or the text of an unexpected exception. Log them on the server, and return a generic message, ideally with an identifier that links the response to the log entry.
- Don't enable `debug=True` outside local development. It returns tracebacks to clients.
- Declare the error responses a path operation can return with `responses`, so they appear in the OpenAPI schema.

## Security

- Enforce authentication and authorization with dependencies. Apply them to every path operation that needs them, at the router or `include_router` level where a whole group needs the same check, so that a new route can't omit them by accident.
- Use the `fastapi.security` utilities, such as `OAuth2PasswordBearer`, `HTTPBearer`, and `APIKeyHeader`, to read credentials from the request and document the scheme in OpenAPI. They extract credentials. They don't verify them, so the verification is the application's own code, or a library chosen for it.
- Check authorization against the resource being accessed, not only the caller's identity. A valid user requesting another user's record is an authorization failure.
- Configure CORS deliberately with Starlette's `CORSMiddleware`. List the allowed origins, methods, and headers, and don't use `"*"`, which cannot be combined with credentials anyway. When the API is not called from browsers on other origins, don't add CORS at all.
- Set input limits. Bound field lengths and collection sizes in models, give list endpoints a maximum page size, and limit request body size, at the ASGI server or a proxy in front of the application, or in the application where the installed Starlette provides a body-size limit.
- Decide whether the interactive documentation and the OpenAPI schema are public. When they aren't, disable them with `docs_url=None`, `redoc_url=None`, and `openapi_url=None`, or protect them.
- When the application runs behind a proxy, configure the ASGI server to trust forwarded headers only from that proxy.

## Configuration

The Python manual covers configuration in general, including validating it at startup and keeping secrets out of committed files. See [Configuration](python.md#configuration). What is specific to FastAPI:

- Model settings as a Pydantic settings class, for example from the pydantic-settings package, which is separate from Pydantic from 2.0. Its fields are validated when it is created, so invalid configuration fails at startup.
- Provide settings to path operations and dependencies through a dependency, such as a cached `get_settings`, rather than through a module-level global that is read directly. Tests can then override it.
- Mark secret fields with Pydantic's `SecretStr`, so that they are not shown when settings are printed or logged.
- Never return settings in a response or expose them in the OpenAPI schema.

## Testing and validation

The Python manual covers testing in general. See [Testing and validation](python.md#testing-and-validation). What is specific to FastAPI:

- Test the application through HTTP, with `TestClient` (HTTPX-based from 0.87.0) or, in async tests, an HTTPX `AsyncClient` with `ASGITransport`. Assert on what a client observes: status codes, response bodies, and headers.
- Use `TestClient` in a `with` block when the test needs the lifespan handler to run. Without it, startup and shutdown don't happen. An `AsyncClient` does not run the lifespan at all. Use a lifespan manager for that, such as the one from the asgi-lifespan package.
- Override dependencies with `app.dependency_overrides`, and clear the overrides after each test, so that tests don't affect one another.
- Test error responses as well as successful ones: validation failures, authentication and authorization failures, not found, and mapped domain errors. Check that each has the application's error shape, and leaks no internal detail.
- Test the behavior behind path operations directly, without HTTP, where it has logic of its own. Keep HTTP tests for the contract: routing, validation, status codes, and response shape.
- Check the OpenAPI schema for unintended changes as part of the project's checks, when clients depend on it.

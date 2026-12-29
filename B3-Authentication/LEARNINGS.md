# Learnings: B3 Authentication

## Cookie-based sessions, JWT and API keys

All three answer the same question: "who is sending this request?" The main difference is where the answer is stored.

| | Cookie-based session | JWT | API key |
|---|---|---|---|
| **What the client holds** | A random session ID | Signed data, such as the user ID and expiry | A long random secret |
| **Where the state lives** | On the server, in a session store | In the token itself | On the server, usually as a hash of the key |
| **How it is sent** | The browser sends the cookie automatically | Usually `Authorization: Bearer <token>`, added by client code | Usually a header, added by client code |
| **Check on each request** | Look up the session | Verify the signature and expiry; no lookup is strictly needed | Look up the key |
| **Revoking** | Easy: delete the session | Hard: valid until it expires, unless the server keeps extra state | Easy: delete the key |
| **Expiry** | Set by the server, can be extended | Fixed when the token is issued | Often none, so keys must be rotated |
| **CSRF risk** | Yes, because cookies are sent automatically. Reduced by `SameSite` cookies and CSRF tokens | No, when sent in a header. Yes, when stored in a cookie | No, when sent in a header |
| **XSS risk** | An `HttpOnly` cookie cannot be read by scripts, but a script can still send requests as the user | A script can steal a token kept in `localStorage` | Should never be in browser code at all |
| **Several servers** | They need a shared session store | Each server only needs the key | They need a shared key store |
| **Identifies** | A logged-in person | A person or a service | Usually an application, not a person |
| **Main weakness** | Needs server-side storage | Difficult to revoke early | Long-lived, so a leak can go unnoticed |

### When to use which

- **Cookie-based sessions:** a normal website where the browser and the server belong together. Simple, and logging out really works.
- **JWT:** APIs used by mobile apps, single-page apps or several services that must check identity without a shared session store.
- **API keys:** one program calling another, such as a script or a partner's server. Not for logging people in.

## Why B3 uses two tokens

A JWT cannot easily be taken back, so a stolen one is a problem until it expires. A very short lifetime would limit that, but users would have to log in all the time. Two tokens solve this:

| | Access token | Refresh token |
|---|---|---|
| Lifetime | 15 minutes | 7 days |
| Used for | Every protected request | Only `POST /auth/refresh` |
| Can be used | Many times until it expires | Once |

Each refresh returns a new pair, and the old refresh token stops working. A stolen refresh token is useless once the real user has refreshed.

**The trade-off:** to make refresh tokens single-use, the server must remember which ones are active. Protected routes also look up the user, so the role is always current. B3 is therefore not fully stateless, and running several servers would need a shared store.

**What B3 does not do:** if an attacker uses a stolen refresh token first, the real user gets a 401 and has to log in again, but the attacker's new tokens keep working. Some systems detect the reuse and cancel all tokens of that user.

## A JWT is signed, not encrypted

Anyone who has the token can decode and read it. The signature only proves that nobody changed it. That is why the tokens contain the user ID, but no email, role or password.

The server must also decide which algorithm it accepts. B3 allows only HS256, so a token that claims the algorithm `none` is rejected.

## 401 or 403?

- **401 Unauthorized:** the server does not know who you are. The token is missing, invalid or expired, or the login was wrong. Logging in may help.
- **403 Forbidden:** the server knows who you are, but you are not allowed to do this. Logging in again does not help. In B3, a normal user gets this from `GET /admin/users`.
- **404 for another user's task:** a 403 would confirm that the task exists. B3 gives the same 404 as for a task that does not exist.

## Storing passwords

- Passwords are **hashed, not encrypted**. A hash cannot be turned back into the password.
- **bcrypt is slow on purpose**, which makes guessing many passwords expensive. The cost setting controls how slow. B3 uses 12.
- bcrypt adds a **random salt**, so two users with the same password get different hashes.
- Login gives the same answer for an unknown email and a wrong password. It also runs bcrypt in both cases, so the response time does not give it away.

## What we ran into

- **bcrypt ignores everything after 72 bytes.** The library refuses longer passwords when hashing, but not when comparing. The first version of the login check would have accepted a 72-byte password with extra text after it. A test proved it, and a length check fixed it.
- **Counting user IDs would have been unsafe.** The data is in memory, so IDs would start again at 1 after a restart. An old token for user 1 could then match a different person. User IDs are random instead.
- **"Check, then delete" is not safe.** Two simultaneous requests could both pass the check before either one deletes the refresh token. Both steps have to happen under one lock. A test sends the same token many times at once and expects exactly one success.
- **The compiler can enforce security.** Task handlers need a `User` parameter that only `requireAuth` provides. Registering one without protection does not compile.
- **Seeing a test fail first is useful.** Before the middleware existed, all 55 combinations of a bad token and a task route got past authentication. That showed the tests really detect the problem.

## My reflections

<!-- To be filled in by the trainee. -->

**What was hardest to understand?**

Understanding JWT authentication and refresh token rotation was the hardest part for me. Initially, I found it difficult to understand how access tokens and refresh tokens work together, how middleware validates a token, and how the server prevents a refresh token from being reused. Understanding the complete authentication flow made these concepts clearer.

**What surprised me most?**

What surprised me most was that JWT tokens are signed but not encrypted. Anyone who has the token can decode its payload, so sensitive information such as passwords should never be stored inside it. I also learned that refresh tokens must be rotated and old tokens must not be reused.

**What would I do differently next time?**

Next time, I would spend more time understanding the authentication flow and planning the API endpoints, token lifecycle, middleware and test cases before implementation. I would continue writing tests alongside each feature and review the implementation step by step. This would help me understand the code better and identify problems earlier.

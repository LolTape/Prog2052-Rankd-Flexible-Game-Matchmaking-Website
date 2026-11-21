// The request was invalid, e.g. a username or password that breaks the rules.
export const HTTP_BAD_REQUEST = 400;

// The user is not logged in, or the session has expired.
export const HTTP_UNAUTHORIZED = 401;

// The user is logged in, but may not do this, e.g. the password they typed to confirm was wrong.
export const HTTP_FORBIDDEN = 403;

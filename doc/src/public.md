# Let anyone look at the page

For an open source project, let people look without signing in. They see everything on the page, but only those who can push to the
repository can promote or mute a test, after they [sign in](monitoring.md#signing-in-with-github).

- `trib serve -people github -public`, or `TRIB_PUBLIC=yes` in the image.
- `trib host -pages -people github -public "one two"`, or `TRIB_PUBLIC="one two"`. Everyone else has to sign in for the other projects, and
  doesn't see their names.

The page publishes source code and check output. Remove a project from the public list before making its repository private.
TRIB checks visibility through the sign-in adapter and keeps the answer for one minute. When that answer expires,
guests lose access unless the adapter confirms that the repository is still public.

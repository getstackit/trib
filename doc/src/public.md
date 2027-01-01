# Let anyone look at the page

For an open source project, let people look without signing in. They see everything on the page, but only those who can push to the
repository can promote or mute a test, after they [sign in](monitoring.md#signing-in-with-github).

- `trib serve -people github -public`, or `TRIB_PUBLIC=yes` in the image.
- `trib host -pages -people github -public "one two"`, or `TRIB_PUBLIC="one two"`. Everyone else has to sign in for the other projects, and
  doesn't see their names.

**Nobody checks that the repository is public.** The page shows its code and what its checks print, so take a project out of this before you
make its repository private.

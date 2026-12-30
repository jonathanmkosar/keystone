# 1118: A person's Waymarks opens on Keystone's own address

December 30, 2026.

Keystone runs a Waymarks for each person on `127.0.0.1` (decision 1107). Its pages have to open on a phone.

**They are at `/waymarks/` on Keystone's address, and their calls are Keystone routes.** It then works wherever Keystone does, through the tunnel, the private network and the home network, with nothing to set up and no second sign-in. Each call is checked and recorded like any other.

What it costs: Waymarks' script runs on Keystone's address, so a flaw in it could make calls as the person. Three things hold that. Waymarks is the owner's own code, built from his checkout and never fetched. Its page keeps its strict policy: no script but its own files, nothing from another site, no frame. And an answer that is not JSON or a stream is always a download.

**Waymarks says where it is from tags in its page** that Keystone fills in (Waymarks' decision 0007). Rewriting its built script would break with its next build.

Not chosen: a port or a host name of its own for each person. The browser would keep the two apart, but the tunnel, the private network and the sign-in would each need a step from the owner for each person.

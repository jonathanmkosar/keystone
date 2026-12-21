# 1057. The page draws everything until it knows, and hiding only tidies

December 20, 2026 · decided in P15-04 · provisional on the mockups for the three screens, which do not exist

## The question

The side menu was a fixed list. Drawn from `GET me/views` it has to say what it shows before the answer is in, when the answer does not come, and for a view the person hid rather than lost. The spec puts the person's own choices under "Settings, General, Menus", and General has been gone since decision 0995.

## The decision

- **Until the views are read, and if they cannot be, the page draws everything**, as it did before there were views.
- **Off and hidden are two things.** A view that is off has no screen: its address says "This is not part of your Keystone", and the parts of other screens that call its routes are not drawn. A view the person hid is only left out of menus: its screen opens from a link, and the parts of it on other screens stay.
- **The choices are a page of Appearance**, `/settings/menus`. It hides any view but chats and Settings, and moves the rows of the side menu. Settings' own pages can be hidden and keep their order.
- **One wrapper, `InView`, at each place that draws a part of another view**, and nothing inside those parts changes.
- **The views are read at sign-in and when the person comes back to the window.**

## Why

- **The server is what refuses.** A page that drew nothing until it knew would be slower for everyone, every time, to spare a person on fewer views a moment of a longer menu. A failed read that emptied the menu would take Keystone away from everyone.
- **A hidden view goes on working**, because the person asked for a shorter menu, not for their schedules to stop.
- **Settings has an order people learned**, in groups a page cannot leave, so an Up button there would mostly do nothing.

## What it costs

- **A person on fewer views sees the whole menu for a moment after sign-in**, and the calls of the first screen may be refused, and are in their log as refused.
- **A part of a view drawn on another screen has to be wrapped by whoever adds it.** Left unwrapped it calls a route that answers 403, and each of these parts already draws nothing when its call fails.
- **`views.order` may name Settings' pages and nothing there moves.**

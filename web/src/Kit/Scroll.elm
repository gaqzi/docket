module Kit.Scroll exposing (Motion(..), Target(..), inContentY, jumpTo, openedScrollTarget, scrollIntoViewIn, scrollTarget, scrollTo)

{-| How the page scrolls: to a card, to what a message opened on it, to another
element, and within a modal.
-}

import Browser.Dom as Dom
import Task


{-| How the page gets to a card: a glide when docket moves the owner, a jump
when the owner moves.
-}
type Motion
    = Glide
    | Jump


{-| Where the page scrolls to: a card, with the element ids of the details a
message opened on it, a briefing by its element id, which is gone to as a card
is, or a stack or a Work line by its element id.
-}
type Target
    = Card String (List String)
    | Briefing String
    | Element String


{-| Scrolls the page to the target. A stack or a session's line is only ever
jumped to, whatever the motion: the owner asked. A glide to a card or a
briefing gives its key, the card's id or the briefing's element id, and the
measured offset back.
-}
scrollTo : Motion -> Target -> Cmd (Maybe { key : String, offset : Maybe Float })
scrollTo motion target =
    case target of
        Card card opened ->
            scrollToCard motion card opened

        Briefing id ->
            scrollIntoView motion { key = id, element = id }

        Element id ->
            jumpTo id |> Cmd.map (\_ -> Nothing)


{-| Scrolls the page for a move to a card: to what the message opened on it, when
it opened any details, and otherwise to the card.
-}
scrollToCard : Motion -> String -> List String -> Cmd (Maybe { key : String, offset : Maybe Float })
scrollToCard motion card opened =
    if List.isEmpty opened then
        scrollIntoView motion { key = card, element = cardElementId card }

    else
        jumpToOpened card opened |> Cmd.map (\_ -> Nothing)


{-| Scrolls the page so the element is in view between the bar and the sync line,
and not at all if it already is. A glide gives the key
and the measured offset back, since a task cannot call a port.
-}
scrollIntoView : Motion -> { key : String, element : String } -> Cmd (Maybe { key : String, offset : Maybe Float })
scrollIntoView motion { key, element } =
    case motion of
        Jump ->
            jumpTo element |> Cmd.map (\_ -> Nothing)

        Glide ->
            offsetShowing element
                |> Task.attempt (Result.map (\( _, offset ) -> Just { key = key, offset = offset }) >> Result.withDefault Nothing)


{-| Scrolls straight to where the element is in view between the bar and the
sync line, and not at all if it already is.
-}
jumpTo : String -> Cmd ()
jumpTo id =
    jumpBy (offsetShowing id)


{-| Scrolls straight to where the card, or its opened details when the card is
too tall for that, are in view between the bar and the sync line. The elements
are measured once the page has drawn the details open.
-}
jumpToOpened : String -> List String -> Cmd ()
jumpToOpened card details =
    jumpBy
        (Task.map3
            (\space foundCard foundDetails ->
                ( space.x
                , openedScrollTarget space.viewport
                    (liftedBy space.top foundCard.element)
                    (List.map (.element >> liftedBy space.top) foundDetails)
                )
            )
            readingSpace
            (Dom.getElement (cardElementId card))
            (Task.sequence (List.map Dom.getElement details))
        )


{-| Scrolls straight to the measured offset, and not at all when there is none.
-}
jumpBy : Task.Task Dom.Error ( Float, Maybe Float ) -> Cmd ()
jumpBy measured =
    measured
        |> Task.andThen
            (\( x, offset ) ->
                case offset of
                    Just y ->
                        Dom.setViewport x y

                    Nothing ->
                        Task.succeed ()
            )
        |> Task.attempt (\_ -> ())


{-| The page's horizontal offset, and the vertical one that brings the element
into view between what stays at the top and the sync line, none when it already
is.
-}
offsetShowing : String -> Task.Task Dom.Error ( Float, Maybe Float )
offsetShowing id =
    Task.map2
        (\space found -> ( space.x, scrollTarget space.viewport (liftedBy space.top found.element) ))
        readingSpace
        (Dom.getElement id)


{-| The page's horizontal offset, the part of the window between what stays at
its top and the room kept at its bottom, and the height of what stays at the
top, by which a measured element is lifted to be compared with that part.
-}
readingSpace : Task.Task Dom.Error { x : Float, viewport : { y : Float, height : Float }, top : { height : Float } }
readingSpace =
    Task.map3
        (\{ viewport } top room ->
            { x = viewport.x
            , viewport = clearOfFixed top room { y = viewport.y, height = viewport.height }
            , top = top
            }
        )
        Dom.getViewport
        fixedAtTop
        roomKept


{-| The height of what stays at the top of the window: the bar's, and under it
the selection button's while beads are ticked.
-}
fixedAtTop : Task.Task Dom.Error { height : Float }
fixedAtTop =
    Task.map2 (\bar selection -> { height = bar.element.height + selection })
        (Dom.getElement "bar")
        -- "selection-bar" is the id BacklogSection.selectionButton gives the
        -- button's line.
        (Dom.getElement "selection-bar"
            |> Task.map (\selection -> selection.element.height)
            -- The only error is that no bead is ticked or the backlog is not shown.
            |> Task.onError (\_ -> Task.succeed 0)
        )


{-| The viewport less the room that is kept for what stays at the top and, at its
bottom, the given room for the sync line and the reload bar.
-}
clearOfFixed : { b | height : Float } -> Float -> { a | height : Float } -> { a | height : Float }
clearOfFixed top room viewport =
    { viewport | height = viewport.height - top.height - room }


{-| The element moved up by the height of what stays at the top, so that a scroll
which brings it to the window's top brings the element itself to the bottom of
what stays there.
-}
liftedBy : { b | height : Float } -> { a | y : Float } -> { a | y : Float }
liftedBy top element =
    { element | y = element.y - top.height }


{-| The room the page keeps at the bottom of the window as it is drawn now: the
sync line's, and under it the reload bar's height while that shows.
-}
roomKept : Task.Task x Float
roomKept =
    -- "reload-bar" is the id TopBar.reloadBar gives the reload bar.
    Dom.getElement "reload-bar"
        |> Task.map (\bar -> syncRoom + bar.element.height)
        -- The only error is that no reload bar is drawn.
        |> Task.onError (\_ -> Task.succeed syncRoom)


{-| The room kept for the sync line at the bottom of the window, in pixels. It
must match the 142px in --sync-room in web/style/Page/bar.css, without the
reload bar's height.
-}
syncRoom : Float
syncRoom =
    142


{-| Scrolls a scrollable element so a child of it is in view, and not at all if
it already is. The page's own scroll is left alone.
-}
scrollIntoViewIn : String -> String -> Cmd ()
scrollIntoViewIn containerId id =
    Task.map3 (\container box found -> ( container, box, found ))
        (Dom.getViewportOf containerId)
        (Dom.getElement containerId)
        (Dom.getElement id)
        |> Task.andThen
            (\( container, box, found ) ->
                let
                    inContent : { y : Float, height : Float }
                    inContent =
                        { y = inContentY { containerY = box.element.y, border = panelBorder, elementY = found.element.y, scrolled = container.viewport.y }
                        , height = found.element.height
                        }
                in
                case scrollTarget container.viewport inContent of
                    Just y ->
                        Dom.setViewportOf containerId container.viewport.x y

                    Nothing ->
                        Task.succeed ()
            )
        |> Task.attempt (\_ -> ())


{-| The width of the scrolled modal's top border, in pixels. It must match the
top border of .file-panel in web/style/Page/modals.css.
-}
panelBorder : Float
panelBorder =
    1


{-| Where an element sits within the scrolled content of its container: its
page position less the container's top and border, plus what is scrolled away.
-}
inContentY : { containerY : Float, border : Float, elementY : Float, scrolled : Float } -> Float
inContentY { containerY, border, elementY, scrolled } =
    elementY - containerY - border + scrolled


{-| The scroll offset that brings the element into the viewport, or Nothing
when it is already inside. An element taller than the viewport is aligned to
its top. The offset is rounded up to a whole pixel, which is all a browser
scrolls by, so the element's bottom edge is not left a fraction out of view.
-}
scrollTarget : { a | y : Float, height : Float } -> { b | y : Float, height : Float } -> Maybe Float
scrollTarget viewport element =
    if element.y < viewport.y || element.height > viewport.height then
        if element.y == viewport.y then
            Nothing

        else
            Just (max 0 element.y)

    else if element.y + element.height > viewport.y + viewport.height then
        Just (max 0 (toFloat (ceiling (element.y + element.height - viewport.height))))

    else
        Nothing


{-| The scroll offset for a card with details just opened, or Nothing when
what is to be shown is already inside the viewport: scrollTarget's for the card
when it fits the viewport, and otherwise for the block from the first opened
detail's top to the last one's bottom. The details are given in the page's
order.
-}
openedScrollTarget : { a | y : Float, height : Float } -> { b | y : Float, height : Float } -> List { b | y : Float, height : Float } -> Maybe Float
openedScrollTarget viewport card details =
    if card.height <= viewport.height then
        scrollTarget viewport card

    else
        Maybe.map2
            (\first last -> scrollTarget viewport { y = first.y, height = last.y + last.height - first.y })
            (List.head details)
            (List.head (List.reverse details))
            |> Maybe.andThen identity


{-| The id of a card's element on the page.
-}
cardElementId : String -> String
cardElementId card =
    -- "card-" is the prefix CardView.card gives a card's id.
    "card-" ++ card

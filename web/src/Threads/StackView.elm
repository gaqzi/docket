module Threads.StackView exposing (Activity(..), FirstPrompt, Source, StackConfig, ViewConfig, board, lanes, send, stack, startedStack, viewBoard)

{-| How a session's stack is drawn: its heading, what it says of its session,
each topic's heading, each source with its line and briefing, its send button,
and the projects the stacks stand in. A stack is given its cards drawn, by
viewBoard with ThreadCard.elm. Every function here is pure.
-}

import Dict exposing (Dict)
import Html exposing (Attribute, Html, button, details, div, h2, h3, h4, span, summary, text)
import Html.Attributes exposing (attribute, class, classList, disabled, id)
import Html.Events exposing (on, onClick)
import Html.Keyed as Keyed
import Html.Lazy
import Json.Decode as Decode
import Kit.Controls exposing (keycapIf, openAttributes, toggledOpen)
import Kit.HeldShift as HeldShift
import Kit.Keys as Keys
import Kit.RichText as RichText exposing (Inline)
import Kit.RichView exposing (FoldEvent(..), LinkEvent, Links, eventLinks, fromFoldEvent, fromLinkEvent, plainText, richText, viewBlocks, viewInlines)
import Kit.Seats as Seats exposing (inSeats, orEmptyNodes)
import Sessions.LastMessages as LastMessages exposing (firstPromptOf, messageEvents)
import Sessions.Removing as Removing exposing (Remove, removeOf, removedLine, viewRemove)
import Sessions.Rename as Rename exposing (Naming, nameParts, namingOf, renameBoxKey, renameButton, unnamed)
import Set
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.ShownSnapshot exposing (calledNow, drawnCard)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Card, Session, Status(..))
import Threads.Press as Press
import Threads.RepeatedTitles as RepeatedTitles
import Threads.ShownThreads exposing (Briefing, ShownGroup, SourceLine(..), StackPlace(..), Stop(..), TopicPlace(..), briefingElementId, briefingStops, groupKeyOf, shownLanes, sourceLines, startHere, stopsOf, topicPlaces)
import Threads.ThreadCard as ThreadCard exposing (SessionOver(..), fromHome, markOf, viewCard)
import Threads.Threads as Threads


{-| What the threads' stacks are drawn from beside the threads' context and
state: whether a report is being opened, the beads' titles, what ThreadCard.elm
is given, and what Rename, Removing and LastMessages draw their parts of a
stack from, with a maker for each of their messages.
-}
type alias ViewConfig msg =
    ThreadCard.ViewConfig
        { restoring : Bool
        , beadTitles : Dict String String
        , rename : Rename.State
        , renameContext : Rename.Context
        , onRename : Rename.Msg -> msg
        , removing : Removing.State
        , onRemoving : Removing.Msg -> msg
        , lastMessages : LastMessages.State
        , onLastMessages : LastMessages.Msg -> msg
        }
        msg


{-| Whether a stack is the one the owner is working in.
-}
type Activity
    = Inactive
    | Active
    | ActiveTyping
    | StartingHere


{-| The button that sends a stack's answers, disabled while none are answered.
While `sending` holds the number of answers on their way it is disabled and
shows a spinner. `refused` is why the last send was not taken, shown below it.
-}
send : { answered : Int, sending : Maybe Int, refused : Maybe String, onSend : msg } -> Html msg
send config =
    viewSend False config


viewSend : Bool -> { answered : Int, sending : Maybe Int, refused : Maybe String, onSend : msg } -> Html msg
viewSend keyed config =
    let
        ( state, spinner, label ) =
            case config.sending of
                Just count ->
                    ( "sending", [ span [ class "spinner" ] [] ], sendingLabel count )

                Nothing ->
                    if config.answered > 0 then
                        ( "with answers", [], sendLabel config.answered )

                    else
                        ( "nothing answered", [], sendLabel config.answered )
    in
    div
        [ class "send"
        , attribute "data-piece" "send"
        , attribute "data-state" state
        ]
        (button [ disabled (state /= "with answers"), onClick config.onSend ] (spinner ++ keycapIf keyed Keys.Send ++ [ text label ])
            :: (config.refused
                    |> Maybe.map (\why -> [ div [ attribute "data-part" "refused", class "refused" ] [ text ("Not sent: " ++ why) ] ])
                    |> Maybe.withDefault []
               )
        )


sendLabel : Int -> String
sendLabel answered =
    if answered == 1 then
        "Send 1 answer"

    else
        "Send " ++ String.fromInt answered ++ " answers"


sendingLabel : Int -> String
sendingLabel count =
    if count == 1 then
        "Sending 1 answer…"

    else
        "Sending " ++ String.fromInt count ++ " answers…"


{-| One session's stack: its header, the flag when it is waiting, each source
with its line, the rest of its briefing and its cards, and its send button.
-}
stack : StackConfig msg -> Html msg
stack config =
    stackUnder [] (unnamed config.session) Nothing [] config


{-| A stack headed by what it calls its session, with its mark, when it has one,
ahead of its sources and, under its
send button, the button that asks to remove it.
-}
removableStack : Naming msg -> Maybe (SessionOver msg) -> Remove msg -> StackConfig msg -> Html msg
removableStack naming mark remove config =
    stackUnder [] naming mark [ ( "remove", viewRemove naming.name remove ) ] config


{-| The first prompt of a session docket started, whether it is open, and the
message of opening or folding it.
-}
type alias FirstPrompt msg =
    { text : String
    , open : Bool
    , onToggle : Bool -> msg
    }


{-| The stack of a session docket started: under its heading it says so, or that
the scheduler started it for `scheduledFor` when that names a bead, and shows
the first prompt, folded as `messageEvents` folds, with the blank lines around
it left out. A land note, when there is one, stands beside the words
that docket started it; without one, "landing" stands there while the session
is landing. What it calls its session, its mark and what is under its send
button are as removableStack has them.
-}
startedStack : FirstPrompt msg -> Maybe String -> Bool -> Maybe String -> Naming msg -> Maybe (SessionOver msg) -> Remove msg -> StackConfig msg -> Html msg
startedStack prompt scheduledFor landing landNote naming mark remove config =
    let
        startedBy : String
        startedBy =
            case scheduledFor of
                Just bead ->
                    "started by the scheduler for " ++ bead

                Nothing ->
                    "started by docket"

        label : Maybe String
        label =
            Snapshot.landingNote { landing = landing, landNote = landNote }
    in
    stackUnder
        [ ( "started"
          , div [ attribute "data-part" "started" ]
                (div [ attribute "data-part" "started-label" ] [ text startedBy ]
                    :: (label |> Maybe.map (\shown -> [ div [ attribute "data-part" "landing" ] [ text shown ] ]) |> Maybe.withDefault [])
                    ++ [ Html.map (fromFoldEvent config.links prompt.onToggle)
                            (lazyFirstPromptEvents prompt.open prompt.text)
                       ]
                )
          )
        ]
        naming
        mark
        [ ( "remove", viewRemove naming.name remove ) ]
        config


type alias StackConfig msg =
    { session : String
    , activity : Activity
    , sources : List ( String, Maybe (Source msg) )
    , answered : Int
    , total : Int
    , sending : Maybe Int
    , refused : Maybe String
    , onSend : msg
    , links : Links msg
    , onToggleBriefing : String -> Bool -> msg
    , waiting : Maybe Snapshot.Waiting
    , waitingOpen : Bool
    , onToggleWaiting : Bool -> msg
    }


{-| The stack's heading, with what renaming adds beside or in place of it.
-}
stackName : Activity -> Naming msg -> Html msg
stackName activity naming =
    let
        title : Html msg
        title =
            h3 []
                (span [ attribute "data-part" "session" ] [ text naming.name ]
                    :: viewActiveLabel activity
                )
    in
    case nameParts title naming ++ renameButton naming of
        [ _ ] ->
            if naming.box == Nothing then
                title

            else
                div [ class "shead-name" ] (nameParts title naming)

        parts ->
            div [ class "shead-name" ] parts


stackUnder : List ( String, Html msg ) -> Naming msg -> Maybe (SessionOver msg) -> List ( String, Html msg ) -> StackConfig msg -> Html msg
stackUnder heading naming mark foot config =
    -- Keyed, and a source that left or a flag or mark not shown stays as an empty node:
    -- Elm's keyed diff moves what follows two neighbours that go at once, which
    -- blurs the field typed in. The prefix keeps a source's key apart from
    -- "head", "started", "waiting", "mark", "send" and "remove".
    Keyed.node "section"
        [ class "stack"
        , id ("stack-" ++ config.session)
        , attribute "data-piece" "stack"
        , attribute "data-state" (activityName config.activity)
        ]
        (( "head"
         , div [ class "shead" ]
            [ stackName config.activity naming
            , viewCount { answered = config.answered, total = config.total }
            ]
         )
            :: heading
            ++ viewFlag config
            :: ( "mark", viewMark mark )
            :: List.concatMap (viewSourceSeat config.links config.onToggleBriefing) config.sources
            ++ [ ( "send", viewSend (config.activity == Active) { answered = config.answered, sending = config.sending, refused = config.refused, onSend = config.onSend } ) ]
            ++ foot
        )


viewMark : Maybe (SessionOver msg) -> Html msg
viewMark mark =
    let
        marked : List (Html msg) -> Html msg
        marked =
            div [ attribute "data-part" "session-mark" ]
    in
    case mark of
        Nothing ->
            text ""

        Just Ended ->
            marked [ text "ended" ]

        Just (ReplacedBy { successor, follow }) ->
            case follow of
                Just onFollow ->
                    marked
                        [ text "replaced by "
                        , button [ attribute "data-part" "successor", onClick onFollow ] [ text successor ]
                        ]

                Nothing ->
                    marked [ text ("replaced by " ++ successor) ]


{-| The flag of a waiting session under the "waiting" key in the stack; an empty
node when it is not waiting.
-}
viewFlag : StackConfig msg -> ( String, Html msg )
viewFlag config =
    ( "waiting"
    , case config.waiting of
        Just waiting ->
            lazyWaiting config.links config.onToggleWaiting config.waitingOpen waiting

        Nothing ->
            text ""
    )


lazyFirstPromptEvents : Bool -> String -> Html FoldEvent
lazyFirstPromptEvents =
    Html.Lazy.lazy2 (\open prompt -> firstPromptEvents open prompt)


{-| A session's first prompt, as `promptEvents` shows a message, but with no
label, and reading "Fold" in place of its first line while open.
-}
firstPromptEvents : Bool -> String -> Html FoldEvent
firstPromptEvents open prompt =
    let
        shown : String
        shown =
            trimBlankLines prompt
    in
    messageEvents
        { part = "first-prompt"
        , label = Nothing
        , openSummary = Just "Fold"
        , open = open
        , doc = RichText.fromText shown
        , viewLine = List.map plainText
        , whole = span [ class "said" ] [ text shown ]
        }


{-| The text without the blank lines before its first and after its last line
with words.
-}
trimBlankLines : String -> String
trimBlankLines prompt =
    let
        dropBlank : List String -> List String
        dropBlank lines =
            case lines of
                line :: rest ->
                    if String.trim line == "" then
                        dropBlank rest

                    else
                        lines

                [] ->
                    []
    in
    String.lines prompt
        |> dropBlank
        |> List.reverse
        |> dropBlank
        |> List.reverse
        |> String.join "\n"


{-| The flag, drawn lazily like `lazyRichText`.
-}
lazyWaiting : Links msg -> (Bool -> msg) -> Bool -> Snapshot.Waiting -> Html msg
lazyWaiting links onToggle open waiting =
    Html.map (fromFoldEvent links onToggle)
        (lazyWaitingEvents waiting.waitingFor open waiting.messageDoc links.prefixes links.project)


lazyWaitingEvents : String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
lazyWaitingEvents =
    Html.Lazy.lazy5 (\waitingFor open message prefixes project -> waitingEvents waitingFor open message prefixes project)


{-| A message of one line is shown whole. A longer one is folded to its first
line, or away entirely when it has none.
-}
waitingEvents : String -> Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
waitingEvents waitingFor open message prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project

        flagAttribute : Attribute FoldEvent
        flagAttribute =
            attribute "data-part" "waiting"

        reason : List (Html FoldEvent)
        reason =
            [ text ("waiting: " ++ waitingFor) ]

        unfolded : List (Html FoldEvent) -> Html FoldEvent
        unfolded below =
            div [ flagAttribute ] (div [ attribute "data-part" "waiting-for" ] reason :: below)

        folded : List (Html FoldEvent) -> RichText.Doc -> Html FoldEvent
        folded line rest =
            div [ flagAttribute ]
                [ details
                    (on "toggle" (Decode.map Toggled toggledOpen) :: openAttributes open)
                    [ summary [] (span [ attribute "data-part" "waiting-for" ] reason :: line)
                    , Html.map Followed (div [ attribute "data-part" "rest" ] [ richText links rest ])
                    ]
                ]
    in
    case RichText.firstLine message of
        Just ( _, [] ) ->
            unfolded [ Html.map Followed (richText links message) ]

        Just ( line, rest ) ->
            folded [ Html.map Followed (span [ attribute "data-part" "first-line" ] (viewInlines links line)) ] rest

        Nothing ->
            if List.isEmpty message then
                unfolded []

            else
                folded [] message


viewCount : { answered : Int, total : Int } -> Html msg
viewCount count =
    span [ attribute "data-part" "count", class "count" ]
        [ span [ attribute "data-part" "figure" ]
            [ text (String.fromInt count.answered ++ "/" ++ String.fromInt count.total) ]
        , span [ attribute "data-part" "label" ] [ text "answered" ]
        ]


activityName : Activity -> String
activityName activity =
    case activity of
        Inactive ->
            "inactive"

        Active ->
            "active"

        ActiveTyping ->
            "active"

        StartingHere ->
            "inactive"


viewActiveLabel : Activity -> List (Html msg)
viewActiveLabel activity =
    case activity of
        Active ->
            [ activeLabel ]

        ActiveTyping ->
            [ activeLabel ]

        StartingHere ->
            []

        Inactive ->
            []


activeLabel : Html msg
activeLabel =
    span [ attribute "data-part" "active-label", class "on" ] [ text "active" ]


{-| A source under its key in the stack, after the seat of the topic heading over
it; an empty node for a heading or source that is not there. The sources of a
topic do not stand inside its heading's element: they would lose the focus when
the heading over them changes.
-}
viewSourceSeat : Links msg -> (String -> Bool -> msg) -> ( String, Maybe (Source msg) ) -> List ( String, Html msg )
viewSourceSeat links onToggle ( key, held ) =
    [ ( "topic-" ++ key, Maybe.withDefault (text "") (Maybe.map viewTopic (Maybe.andThen .topic held)) )
    , ( "source-" ++ key, Maybe.withDefault (text "") (Maybe.map (viewSource links onToggle) held) )
    ]


viewTopic : String -> Html msg
viewTopic heading =
    h4 [ attribute "data-part" "topic" ] [ text heading ]


{-| A source of a stack: its name, the set of threads under its briefing, its
title when it is a bead that has one, its briefing, whether the owner folded
it, and its cards. stop says, when the keys stop at the briefing, the id of its
element and whether the owner is on it. topic is the heading of its topic, when it is
the first under it; indented, whether it stands under one; followUp, whether it
stands under the thread it continues; named, whether it has a source line.
-}
type alias Source msg =
    { name : String
    , set : String
    , title : Maybe String
    , briefing : RichText.Doc
    , stop : Maybe { id : String, active : Bool }
    , folded : Bool
    , cards : List ( String, Html msg )
    , topic : Maybe String
    , indented : Bool
    , followUp : Bool
    , named : Bool
    , repeated : Bool
    }


viewSource : Links msg -> (String -> Bool -> msg) -> Source msg -> Html msg
viewSource links onToggle source =
    -- Keyed so a card keeps its DOM nodes when another is inserted before it
    -- within the source.
    Keyed.node "div"
        [ attribute "data-part" "source", classList [ ( "src", True ), ( "under-topic", source.indented ), ( "follow-up", source.followUp ) ] ]
        (( "briefing"
         , if source.repeated then
            lazyRepeatedLine links source

           else if source.named then
            lazyBriefing links onToggle source

           else
            text ""
         )
            :: source.cards
        )


{-| A source's line and briefing, drawn lazily like `lazyRichText`. The title
goes in as a string, empty for none, as a new `Just` would defeat the laziness.
-}
lazyBriefing : Links msg -> (String -> Bool -> msg) -> Source msg -> Html msg
lazyBriefing links onToggle source =
    Html.map (fromFoldEvent links (onToggle source.set))
        (lazyBriefingEvents source.name (Maybe.withDefault "" source.title) source.folded source.briefing links.prefixes links.project (Maybe.withDefault "" (Maybe.map .id source.stop)) (Maybe.map .active source.stop == Just True))


{-| The source and the first line of a briefing that is drawn whole higher up,
which neither folds nor is a stop.
-}
lazyRepeatedLine : Links msg -> Source msg -> Html msg
lazyRepeatedLine links source =
    Html.map (fromLinkEvent links)
        (lazyRepeatedLineEvents source.name (Maybe.withDefault "" source.title) source.briefing links.prefixes links.project)


lazyRepeatedLineEvents : String -> String -> RichText.Doc -> List String -> String -> Html LinkEvent
lazyRepeatedLineEvents =
    Html.Lazy.lazy5 (\name title briefing prefixes project -> repeatedLine name title briefing prefixes project)


repeatedLine : String -> String -> RichText.Doc -> List String -> String -> Html LinkEvent
repeatedLine name title briefing prefixes project =
    div [ attribute "data-part" "briefing", attribute "data-state" "repeated" ]
        [ div [ attribute "data-part" "source-line" ]
            (sourceLineParts (eventLinks prefixes project)
                (sourceName name title)
                (RepeatedTitles.briefing { project = project, prefixes = prefixes } name title briefing).line
            )
        ]


lazyBriefingEvents : String -> String -> Bool -> RichText.Doc -> List String -> String -> String -> Bool -> Html FoldEvent
lazyBriefingEvents =
    Html.Lazy.lazy8 (\name title folded briefing prefixes project stop active -> briefingEvents name title folded briefing prefixes project stop active)


briefingEvents : String -> String -> Bool -> RichText.Doc -> List String -> String -> String -> Bool -> Html FoldEvent
briefingEvents name title folded briefing prefixes project stop active =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project

        { line, rest } =
            RepeatedTitles.briefing { project = project, prefixes = prefixes } name title briefing

        parts : List (Html FoldEvent)
        parts =
            List.map (Html.map Followed) (sourceLineParts links (sourceName name title) line)

        lineAttribute : Attribute FoldEvent
        lineAttribute =
            attribute "data-part" "source-line"

        briefingAttributes : List (Attribute FoldEvent)
        briefingAttributes =
            attribute "data-part" "briefing"
                :: (if stop == "" then
                        []

                    else
                        [ id stop
                        , attribute "data-place"
                            (if active then
                                "focused"

                             else
                                "none"
                            )
                        ]
                   )
    in
    if List.isEmpty rest then
        div briefingAttributes [ div [ lineAttribute ] parts ]

    else
        details
            (briefingAttributes
                ++ on "toggle" (Decode.map Toggled toggledOpen)
                :: openAttributes (not folded)
            )
            [ summary [ lineAttribute ] parts
            , Html.map Followed (div [ attribute "data-part" "rest" ] (viewBlocks links rest))
            ]


{-| What a source or a topic is called: its name, with its title when it has one.
-}
sourceName : String -> String -> String
sourceName name title =
    if title == "" then
        name

    else
        name ++ ": " ++ title


sourceLineParts : Links msg -> String -> Maybe (List Inline) -> List (Html msg)
sourceLineParts links name line =
    span [ attribute "data-part" "source-name" ] [ text name ]
        :: (case line of
                Just inlines ->
                    [ text " · ", span [ attribute "data-part" "first-line" ] (viewInlines links inlines) ]

                Nothing ->
                    []
           )


{-| One project: its name over the stacks it is given, one under another,
each keyed by its session so a stack keeps its place in the page as others come and go.
-}
board : { project : String, stacks : List ( String, Html msg ) } -> Html msg
board config =
    div [ attribute "data-piece" "board", attribute "data-state" "default" ]
        [ h2 [ attribute "data-part" "project" ] [ text config.project ]
        , Keyed.node "div" [ class "board-stacks" ] config.stacks
        ]


{-| The projects in a row that wraps, each under the key it is given.
-}
lanes : List ( String, Html msg ) -> Html msg
lanes boards =
    Keyed.node "div" [ attribute "data-piece" "lanes", attribute "data-state" "default" ] boards


{-| The threads' projects; nothing while a report is being opened.
-}
viewBoard : ViewConfig msg -> Threads.Context -> Threads.State -> List (Html msg)
viewBoard config context state =
    if not config.restoring then
        [ lanes (orEmptyNodes (inSeats state.seats (List.map (\( project, entries ) -> ( project, viewProject config context state ( project, entries ) )) (shownLanes (Threads.shown context state config.press))))) ]

    else
        []


viewProject : ViewConfig msg -> Threads.Context -> Threads.State -> ( String, List ( String, StackPlace ) ) -> List Seats.Seat -> Html msg
viewProject config context state ( project, entries ) seats =
    board
        { project = fromHome context.board.home project, stacks = orEmptyNodes (inSeats seats (List.map (Tuple.mapSecond (viewEntry config context state)) entries)) }


viewEntry : ViewConfig msg -> Threads.Context -> Threads.State -> StackPlace -> List Seats.Seat -> Html msg
viewEntry config context state entry seats =
    case entry of
        Stacked session sources ->
            viewSession config context state session sources seats

        Gone removal ->
            removedLine { name = removal.name, unsent = removal.unsent, refused = removal.refused }


viewSession : ViewConfig msg -> Threads.Context -> Threads.State -> Session -> List ShownGroup -> List Seats.Seat -> Html msg
viewSession config context state session sources seats =
    let
        page : Threads.Shown Press.State
        page =
            Threads.shown context state config.press

        shown : List Card
        shown =
            List.concatMap .cards sources

        positions : Dict String Int
        positions =
            shown
                |> List.indexedMap (\index c -> ( c.id, index + 1 ))
                |> Dict.fromList

        lines : List SourceLine
        lines =
            sourceLines sources

        viewGroup : ( TopicPlace, ShownGroup ) -> ( SourceLine, Maybe Briefing ) -> List Seats.Seat -> Source msg
        viewGroup ( place, group ) ( line, stop ) cardSeats =
            let
                first : Card
                first =
                    group.first

                drawnBriefing : RichText.Doc
                drawnBriefing =
                    if line /= NoLine then
                        first.briefingDoc

                    else
                        []

                above : RepeatedTitles.Above
                above =
                    RepeatedTitles.above { project = session.project, prefixes = context.board.prefixes }
                        first.source
                        (Maybe.withDefault "" (Dict.get first.source config.beadTitles))
                        first.briefingDoc
            in
            { name = first.source
            , set = group.set
            , title = Dict.get first.source config.beadTitles
            , briefing = drawnBriefing
            , stop = Maybe.map (\briefing -> { id = briefingElementId briefing, active = state.focused == Just (BriefingStop briefing) }) stop
            , folded = Set.member ( session.session, group.set ) state.foldedBriefings
            , cards = orEmptyNodes (inSeats cardSeats (List.map (\c -> ( c.id, \_ -> viewCard config context state session above (Maybe.withDefault 0 (Dict.get c.id positions)) c )) group.cards))
            , topic =
                case place of
                    FirstOfTopic topic ->
                        Just (sourceName topic (Maybe.withDefault "" (Dict.get topic config.beadTitles)))

                    _ ->
                        Nothing
            , indented = place /= NoTopic
            , followUp = group.under /= Nothing
            , named = line /= NoLine
            , repeated = line == RepeatedLine
            }
    in
    (session.firstPrompt
        |> Maybe.map
            (\prompt ->
                startedStack
                    (firstPromptOf config.onLastMessages config.lastMessages session.session prompt)
                    session.scheduledFor
                    session.landing
                    session.landNote
            )
        |> Maybe.withDefault removableStack
    )
        (namingOf config.onRename config.renameContext (HeldShift.shiftKey config.onHeldShift config.touch config.heldShift renameBoxKey) config.rename { session = session.session, project = "" } (calledNow context session))
        (markOf config context state session)
        (removeOf config.onRemoving config.removing session)
        { session = session.session
        , activity =
            if List.any (\c -> state.typing == Just c.id) shown then
                ActiveTyping

            else if List.any (\stop -> state.focused == Just stop) (stopsOf session.session sources) then
                Active

            else if state.focused == Nothing && List.any (\c -> startHere page == Just c.id) shown then
                StartingHere

            else
                Inactive
        , sources = inSeats seats (List.map2 (\(( _, group ) as placed) line -> ( groupKeyOf page group.first, viewGroup placed line )) (topicPlaces sources) (List.map2 Tuple.pair lines (briefingStops session.session sources)))
        , answered = List.length (List.filter (\c -> (drawnCard context c).status == Answered) session.cards)
        , total = List.length shown
        , sending = Maybe.map List.length (UnsentChanges.sending session.session context.sync)
        , refused = Refusals.why (Change.OnSend session.session) (UnsentChanges.refusals context.sync)
        , onSend = config.onThreads (Threads.SendPressed session.session)
        , links = config.links session
        , onToggleBriefing = \set isOpen -> config.onThreads (Threads.BriefingToggled session.session set isOpen)
        , waiting = session.waiting
        , waitingOpen = Set.member session.session state.openWaiting
        , onToggleWaiting = \isOpen -> config.onThreads (Threads.WaitingToggled session.session isOpen)
        }

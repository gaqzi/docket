module Page.TopBar exposing (Context, Msg(..), Notifying(..), Shown, State, bar, decoder, encodePush, initial, masthead, notice, notifyingMasthead, pushReportedMsg, reloadBar, reportStep, syncLine, tabs, update, viewBar, viewMasthead, viewSync)

{-| What stays at the top of the window, the bar with its section links, counts
and notifications, and the lines that say how the page stands: the sync line,
the notice of a filed report and the offer to reload.
-}

import Connection.Connection as Connection
import Connection.Effect exposing (Effect(..))
import Html exposing (Html, a, br, button, div, h1, nav, p, text)
import Html.Attributes exposing (attribute, class, href, id)
import Html.Events exposing (onClick, preventDefaultOn)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (plainClick)
import Kit.ReportStep as ReportStep
import Page.SyncLine as SyncLine
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.UnsentChanges as UnsentChanges
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Snapshot as Snapshot exposing (Card, Session, Snapshot, Status(..))
import State.Snapshot.Push as Push


{-| What the shell reported of web push; nothing before it did.
-}
type alias State =
    Maybe Push.Found


initial : State
initial =
    Nothing


{-| What the bar reads of the page and does not own.
-}
type alias Context =
    { board : Snapshot
    , sync : UnsentChanges.Queue
    }


{-| What the bar shows of the page's other components: ready counts the ready
beads, unread the Feed's unread entries, and the hint to the key list shows when
hinted says so.
-}
type alias Shown msg =
    { screen : String
    , restoring : Maybe String
    , drawn : Snapshot
    , ready : Maybe Int
    , unread : Int
    , hinted : Bool
    , hint : Html msg
    , start : Html msg
    , report : Html msg
    , reports : Html msg
    , onOpen : String -> msg
    }


type Msg
    = NotifyPressed
    | PushFound (Maybe Push.Found)
    | PushTurnedOn Push.Subscription
    | PushTurnedOff Push.Subscription


{-| A press on the notify button asks the shell to end the subscription while the
button shows notifications on, else to subscribe with docket's key; nothing
without the button.
-}
update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        NotifyPressed ->
            ( state
            , Maybe.map2
                (\held found ->
                    AskPush
                        (if notificationsOn context.sync held found then
                            Encode.object [ ( "off", Encode.bool True ) ]

                         else
                            Encode.object [ ( "on", Encode.string held.key ) ]
                        )
                )
                context.board.notifications
                state
                |> Maybe.map List.singleton
                |> Maybe.withDefault []
            )

        PushFound found ->
            ( found, [] )

        PushTurnedOn device ->
            ( Maybe.map (\push -> { push | endpoint = Just device.endpoint }) state
            , [ Made (Change.draft (Change.Notify { on = True, device = device })) ]
            )

        PushTurnedOff device ->
            ( Maybe.map (\push -> { push | endpoint = Nothing }) state
            , [ Made (Change.draft (Change.Notify { on = False, device = device })) ]
            )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        NotifyPressed ->
            ReportStep.Listed "NotifyPressed"

        PushFound _ ->
            ReportStep.Listed "PushFound"

        PushTurnedOn _ ->
            ReportStep.Listed "PushTurnedOn"

        PushTurnedOff _ ->
            ReportStep.Listed "PushTurnedOff"


{-| Whether notifications show as on for this device: as the owner's newest
change the snapshot does not show says, else when docket holds the browser's
subscription.
-}
notificationsOn : UnsentChanges.Queue -> Snapshot.Notifications -> Push.Found -> Bool
notificationsOn sync held found =
    case notifying sync of
        Just on ->
            on

        Nothing ->
            found.endpoint
                |> Maybe.map (\endpoint -> List.member endpoint held.devices)
                |> Maybe.withDefault False


{-| Whether the newest Notify the snapshot does not show yet turns notifications
on; Nothing when there is none.
-}
notifying : UnsentChanges.Queue -> Maybe Bool
notifying queue =
    UnsentChanges.unshown queue
        |> List.filterMap
            (\c ->
                case c.action of
                    Change.Notify notify ->
                        Just notify.on

                    _ ->
                        Nothing
            )
        |> List.reverse
        |> List.head


{-| Reads what the shell reports of web push; Nothing for anything else.
-}
pushReportedMsg : Decode.Value -> Maybe Msg
pushReportedMsg value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.field "found" (Decode.map PushFound (Decode.nullable Push.foundDecoder))
            , Decode.field "turnedOn" (Decode.map PushTurnedOn Push.subscriptionDecoder)
            , Decode.field "turnedOff" (Decode.map PushTurnedOff Push.subscriptionDecoder)
            ]
        )
        value
        |> Result.toMaybe


{-| The saved report of web push; none is read from a page saved before it.
-}
decoder : Decoder State
decoder =
    Decode.oneOf [ Decode.field "push" (Decode.map Just Push.foundDecoder), Decode.succeed Nothing ]


{-| What the shell reported of web push; nothing before it did.
-}
encodePush : State -> List ( String, Encode.Value )
encodePush push =
    push
        |> Maybe.map (\found -> [ ( "push", Push.encodeFound found ) ])
        |> Maybe.withDefault []


{-| The unsent changes of both queues and the connection's sentence in one line;
an empty node when there is neither, so that the line's coming and going leaves
the rest of the page in place.
-}
viewSync : msg -> { page | sync : UnsentChanges.Queue, priorities : UnsentPriorities.Queue, connection : Connection.State } -> Html msg
viewSync onReload page =
    let
        unsent : { count : Int, wait : Maybe Int }
        unsent =
            SyncLine.unsentChanges page
    in
    case List.filterMap identity [ SyncLine.sentence unsent, Connection.line page.connection ] of
        [] ->
            text ""

        sentences ->
            syncLine
                { message = String.join " " sentences
                , onReload =
                    if unsent.wait /= Nothing || Connection.line page.connection /= Nothing then
                        Just onReload

                    else
                        Nothing
                }


{-| What stays at the top of the window on every section.
-}
viewBar : Shown msg -> Html msg
viewBar config =
    bar
        { tabs =
            tabs
                { current = config.screen
                , waiting = Maybe.map (\counts -> counts.open + counts.parked) (mastheadCounts config)
                , blocked = Snapshot.blockedCount config.drawn
                , idle = Snapshot.idleCount config.drawn
                , ready = config.ready
                , unread = config.unread
                , onOpen = config.onOpen
                }
        , hint =
            if config.hinted then
                config.hint

            else
                text ""
        , start = config.start
        , report = config.report
        , reports = config.reports
        }


{-| The stack counts over the threads, with the page's word on notifications
where docket and the browser both can; nothing on the other sections.
-}
viewMasthead : (Msg -> msg) -> { screen : String, restoring : Maybe String, drawn : Snapshot, board : Snapshot, sync : UnsentChanges.Queue } -> State -> Html msg
viewMasthead toMsg page state =
    if page.screen /= "board" then
        text ""

    else
        case Maybe.map2 (notifyingOf toMsg page.sync) page.board.notifications state of
            Just shown ->
                notifyingMasthead (mastheadCounts page) shown

            Nothing ->
                masthead (mastheadCounts page)


notifyingOf : (Msg -> msg) -> UnsentChanges.Queue -> Snapshot.Notifications -> Push.Found -> Notifying msg
notifyingOf toMsg sync held found =
    if found.blocked then
        Blocked

    else
        Offered
            { on = notificationsOn sync held found
            , refused = Refusals.why Change.OnNotifications (UnsentChanges.refusals sync)
            , onPress = toMsg NotifyPressed
            }


{-| The masthead's counts, none while a report restores.
-}
mastheadCounts : { page | restoring : Maybe String, drawn : Snapshot } -> Maybe { stacks : Int, open : Int, answered : Int, parked : Int }
mastheadCounts page =
    if page.restoring == Nothing then
        Just (countShown page.drawn.sessions)

    else
        Nothing


{-| The stacks with a shown card, and their shown cards by status.
-}
countShown : List Session -> { stacks : Int, open : Int, answered : Int, parked : Int }
countShown sessions =
    let
        counted : List (List Card)
        counted =
            List.map (\s -> List.filter (not << Snapshot.isGone) s.cards) sessions
                |> List.filter (not << List.isEmpty)

        withStatus : Status -> Int
        withStatus status =
            List.length (List.filter (\c -> c.status == status) (List.concat counted))
    in
    { stacks = List.length counted
    , open = withStatus Open
    , answered = withStatus Answered
    , parked = withStatus Later
    }


{-| The page's heading, over a line that counts the stacks and their open,
answered and parked cards. With no counts it is the heading alone.
-}
masthead : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Html msg
masthead counts =
    headed counts []


{-| What the masthead says of notifications: a button that shows whether they are
on for this device, over why the last press was not applied, or that the browser
refuses them.
-}
type Notifying msg
    = Offered { on : Bool, refused : Maybe String, onPress : msg }
    | Blocked


{-| The masthead with its word on notifications under the count.
-}
notifyingMasthead : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> Notifying msg -> Html msg
notifyingMasthead counts word =
    headed counts
        (case word of
            Offered offer ->
                button [ attribute "data-part" "notify", onClick offer.onPress ]
                    [ text
                        (if offer.on then
                            "Notifying this device"

                         else
                            "Notify me"
                        )
                    ]
                    :: (offer.refused
                            |> Maybe.map (\why -> [ div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ] ])
                            |> Maybe.withDefault []
                       )

            Blocked ->
                [ p [ attribute "data-part" "blocked" ] [ text "Notifications are blocked for docket in this browser" ] ]
        )


headed : Maybe { stacks : Int, open : Int, answered : Int, parked : Int } -> List (Html msg) -> Html msg
headed counts below =
    div [ attribute "data-piece" "masthead", attribute "data-state" "default" ]
        ((case counts of
            Just shown ->
                [ p [ attribute "data-part" "summary" ] [ text (summaryLine shown) ] ]

            Nothing ->
                []
         )
            ++ below
        )


summaryLine : { stacks : Int, open : Int, answered : Int, parked : Int } -> String
summaryLine counts =
    String.fromInt counts.stacks
        ++ (if counts.stacks == 1 then
                " stack: "

            else
                " stacks: "
           )
        ++ String.fromInt counts.open
        ++ " open, "
        ++ String.fromInt counts.answered
        ++ " answered, "
        ++ String.fromInt counts.parked
        ++ " parked"


{-| The links to the Threads, Work, Backlog, Feed and Trends sections, the current
screen's marked; Threads counts the threads waiting and Work the units and
sessions that wait on the owner in their terminal, then the idle sessions, when
there are any. Backlog counts the ready beads, none included, unless there is no
count yet. Feed counts the unread entries, when there are any. Trends has no
count. A plain click
sends `onOpen` with the section's screen; any other click is the browser's.
-}
tabs : { current : String, waiting : Maybe Int, blocked : Int, idle : Int, ready : Maybe Int, unread : Int, onOpen : String -> msg } -> Html msg
tabs config =
    let
        tab : { screen : String, address : String, name : String } -> Html msg
        tab shown =
            a
                (href shown.address
                    :: preventDefaultOn "click" (plainClick (config.onOpen shown.screen))
                    :: (if shown.screen == config.current then
                            [ attribute "aria-current" "page" ]

                        else
                            []
                       )
                )
                [ text shown.name ]

        threads : String
        threads =
            case config.waiting of
                Just 0 ->
                    "Threads"

                Just waiting ->
                    "Threads (" ++ String.fromInt waiting ++ ")"

                Nothing ->
                    "Threads"

        workCounts : String
        workCounts =
            [ ( config.blocked, "blocked" ), ( config.idle, "idle" ) ]
                |> List.filter (\( count, _ ) -> count > 0)
                |> List.map (\( count, word ) -> String.fromInt count ++ " " ++ word)
                |> String.join ", "

        workName : String
        workName =
            if workCounts == "" then
                "Work"

            else
                "Work (" ++ workCounts ++ ")"

        backlogName : String
        backlogName =
            case config.ready of
                Just ready ->
                    "Backlog (" ++ String.fromInt ready ++ " ready)"

                Nothing ->
                    "Backlog"

        feedName : String
        feedName =
            if config.unread == 0 then
                "Feed"

            else
                "Feed (" ++ String.fromInt config.unread ++ ")"

        -- How much room the names take, which the style cannot measure.
        length : String
        length =
            namesLength (String.length (threads ++ workName ++ backlogName ++ feedName ++ "Trends"))
    in
    nav [ attribute "data-piece" "tabs", attribute "data-state" "default", attribute "data-names" length ]
        [ tab { screen = "board", address = "/", name = threads }
        , tab { screen = "work", address = "/work", name = workName }
        , tab { screen = "backlog", address = "/backlog", name = backlogName }
        , tab { screen = "feed", address = "/feed", name = feedName }
        , tab { screen = "trends", address = "/trends", name = "Trends" }
        ]


{-| Which widths the section names, of this many characters together, need a
second line at: "long" ones on any phone, "full" ones on a narrow phone only.
-}
namesLength : Int -> String
namesLength characters =
    if characters > 50 then
        "long"

    else if characters > 40 then
        "full"

    else
        "short"


{-| The bar fixed at the top of the window: the page's heading, the section
links, the hint to the key list, the start button, the Report button and the
Reports button.
-}
bar : { tabs : Html msg, hint : Html msg, start : Html msg, report : Html msg, reports : Html msg } -> Html msg
bar config =
    div [ id "bar", attribute "data-piece" "bar", attribute "data-state" "default" ]
        [ h1 [] [ text "Docket" ]
        , config.tabs
        , config.hint
        , config.start
        , config.report
        , config.reports
        ]


{-| The line at the bottom of the window about the changes on their way to docket
and whether docket can be reached. With onReload it offers to load the page anew,
on a row under the message.
-}
syncLine : { message : String, onReload : Maybe msg } -> Html msg
syncLine config =
    div
        [ class "sync-line"
        , attribute "data-piece" "sync"
        , attribute "data-state" "default"
        , attribute "role" "status"
        ]
        (case config.onReload of
            Nothing ->
                [ text config.message ]

            Just onReload ->
                text (config.message ++ " ") :: br [] [] :: reloadOffer onReload
        )


{-| The line that says a report was filed.
-}
notice : String -> Html msg
notice message =
    div
        [ id "report-notice"
        , class "report-notice"
        , attribute "data-piece" "notice"
        , attribute "data-state" "default"
        ]
        [ text message ]


{-| The bar offering to load the newer page the server has, of which only
"Reload" can be pressed.
-}
reloadBar : { onReload : msg } -> Html msg
reloadBar config =
    div
        [ id "reload-bar"
        , class "reload-bar"
        , attribute "data-piece" "reload"
        , attribute "data-state" "default"
        ]
        (text "A newer version is ready. "
            :: br [] []
            :: reloadOffer config.onReload
        )


{-| The "Reload" button and what a press of it loses.
-}
reloadOffer : msg -> List (Html msg)
reloadOffer onReload =
    [ button [ onClick onReload, attribute "data-reload" "" ] [ text "Reload" ]
    , text " (text you have typed but not sent is lost)"
    ]

module Piece exposing (BeadTitle(..), Notifying(..), bar, beadTitle, feed, feedEntry, keyList, keysHint, lostThread, masthead, notice, notifyingMasthead, reloadBar, startBox, startButton, syncLine, tabs, threadlessKeyList)

import Controls exposing (keycap, keycapOf, plainClick, unsentLabel)
import Html exposing (Attribute, Html, a, article, br, button, div, fieldset, h1, h3, input, label, legend, nav, p, span, text, textarea)
import Html.Attributes exposing (attribute, checked, class, disabled, href, id, name, placeholder, style, tabindex, type_, value)
import Html.Events exposing (onClick, onInput, preventDefaultOn)
import Html.Keyed as Keyed
import Keys
import Reporter
import RichText
import RichView exposing (Anchor, Links, richText)


{-| What the title box holds: the title read, or why there is none.
-}
type BeadTitle
    = TitleShown String
    | TitleFailed String


{-| The box that shows a bead's title while the pointer is on its link. With an
anchor it is placed under the link; with none it is drawn where it is put.
-}
beadTitle : { anchor : Maybe Anchor, content : BeadTitle } -> Html msg
beadTitle config =
    let
        ( state, words ) =
            case config.content of
                TitleShown title ->
                    ( "title", title )

                TitleFailed error ->
                    ( "error", error )

        box : List (Attribute a) -> Html a
        box extra =
            div
                ([ class "bead-title-box"
                 , attribute "data-piece" "bead-title"
                 , attribute "data-state" state
                 ]
                    ++ extra
                )
                [ text words ]
    in
    case config.anchor of
        Nothing ->
            box []

        Just anchor ->
            div
                [ class "bead-title-place"
                , style "position" "absolute"
                , style "top" (String.fromFloat anchor.bottom ++ "px")
                , style "left" "0"
                , style "right" "0"
                , style "display" "flex"
                , style "pointer-events" "none"
                ]
                [ div
                    [ style "flex-basis" (String.fromFloat anchor.left ++ "px")
                    , style "flex-shrink" "1"
                    , style "flex-grow" "0"
                    ]
                    []
                , box [ style "flex-shrink" "0" ]
                ]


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
notifyingMasthead counts notifying =
    headed counts
        (case notifying of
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


{-| The links to the Threads, Work, Backlog and Feed tabs, the current screen's marked;
Threads counts the threads waiting and Work the units and sessions that wait on
the owner in their terminal, then the idle sessions, when there are any. Backlog counts the ready beads, none
included, unless there is no count yet. Feed counts the unread entries, when
there are any. A plain click sends
`onOpen` with the tab's screen; any other click is the browser's.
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
            namesLength (String.length (threads ++ workName ++ backlogName ++ feedName))
    in
    nav [ attribute "data-piece" "tabs", attribute "data-state" "default", attribute "data-names" length ]
        [ tab { screen = "board", address = "/", name = threads }
        , tab { screen = "work", address = "/work", name = workName }
        , tab { screen = "backlog", address = "/backlog", name = backlogName }
        , tab { screen = "feed", address = "/feed", name = feedName }
        ]


{-| Which widths the tabs' names, of this many characters together, need a
second line at: "long" ones on any phone, "full" ones on a narrow phone only.
-}
namesLength : Int -> String
namesLength characters =
    if characters > 52 then
        "long"

    else if characters > 48 then
        "full"

    else
        "short"


{-| The Feed tab: the given entries under their ids, or that there is nothing to
read.
-}
feed : List ( String, Html msg ) -> Html msg
feed entries =
    let
        ( state, shown ) =
            if List.isEmpty entries then
                ( "empty", [ ( "nothing", p [] [ text "Nothing to read" ] ) ] )

            else
                ( "default", entries )
    in
    Keyed.node "section" [ attribute "data-piece" "feed", attribute "data-state" state ] shown


{-| An unread entry of the feed: its title, who posted it and when, its text, why
docket refused to mark it read, and "Mark read".
-}
feedEntry :
    { links : Links msg
    , title : String
    , titleDoc : RichText.Doc
    , session : String
    , project : String
    , time : String
    , doc : RichText.Doc
    , refused : Maybe String
    , onRead : msg
    }
    -> Html msg
feedEntry config =
    article [ attribute "data-piece" "feed-entry", attribute "data-state" "default" ]
        [ div [ attribute "data-part" "title" ] [ richText config.links config.titleDoc ]
        , div [ attribute "data-part" "about" ]
            [ span [] [ text config.session ]
            , span [] [ text config.project ]
            , span [] [ text config.time ]
            ]
        , richText config.links config.doc
        , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused" ] [ text ("Not sent: " ++ why) ]

            Nothing ->
                text ""
        , button
            [ attribute "data-part" "mark-read"
            , type_ "button"
            , attribute "aria-label" ("Mark read " ++ config.title)
            , onClick config.onRead
            ]
            [ text "Mark read" ]
        ]


{-| The hint beside the Report button that names the key which shows the key list.
-}
keysHint : Html msg
keysHint =
    span [ attribute "data-part" "keys-hint", class "hint" ]
        (keycapOf Keys.ToggleKeyList ++ [ text (meaningOf Keys.ToggleKeyList) ])


meaningOf : Keys.Action -> String
meaningOf action =
    Keys.table
        |> List.filter (\row -> Keys.keyOf action == List.head row.keys)
        |> List.head
        |> Maybe.map .meaning
        |> Maybe.withDefault ""


{-| The panel that lists every key the page takes, the page's keys then a card's,
with a Close button.
-}
keyList : { onClose : msg } -> Html msg
keyList config =
    keyPanel config.onClose
        [ keyGroup "On the page" (rowsIn Keys.Page)
        , keyGroup "On a thread" (rowsIn Keys.Card)
        ]


{-| The key list of a tab that shows no thread: only the report, key
list and close keys work there, and a bead's keys where beads are listed.
-}
threadlessKeyList : { onClose : msg, beads : Bool } -> Html msg
threadlessKeyList config =
    let
        works : Keys.Row -> Bool
        works row =
            List.member (row.action 0) [ Keys.OpenReport, Keys.ToggleKeyList, Keys.Close ]
    in
    keyPanel config.onClose
        (keyGroup "On the page" (List.filter works (rowsIn Keys.Page))
            :: (if config.beads then
                    [ keyGroup "On a bead" (rowsIn Keys.Bead) ]

                else
                    []
               )
        )


{-| The dialog that says the thread being typed in went, over the whole page, with
its question, what was typed, if anything, and an OK button. The button is left
out of the Tab order, so that Enter and Space never press it.
-}
lostThread : { question : String, typed : String, sent : Bool, onClose : msg } -> Html msg
lostThread config =
    let
        words : String
        words =
            if config.sent then
                "This thread was sent from another page while you were typing"

            else
                "This thread was withdrawn while you were typing"
    in
    div [ class "lost-thread-cover" ]
        [ div
            [ class "lost-thread"
            , attribute "data-piece" "lost-thread"
            , attribute "data-state" "default"
            , attribute "role" "alertdialog"
            , attribute "aria-modal" "true"
            , attribute "aria-label" words
            ]
            [ p [ attribute "data-part" "notice" ] [ text words ]
            , p [ attribute "data-part" "question", class "question" ] [ text config.question ]
            , if String.trim config.typed == "" then
                text ""

              else
                p [ attribute "data-part" "typed" ] [ text config.typed ]
            , button [ attribute "data-part" "close", tabindex -1, onClick config.onClose ] [ text "OK" ]
            ]
        ]


keyPanel : msg -> List (Html msg) -> Html msg
keyPanel onClose groups =
    div
        [ class "key-list"
        , attribute "data-piece" "key-list"
        , attribute "data-state" "default"
        ]
        (div [ class "key-list-head" ] [ button [ attribute "data-part" "close", onClick onClose ] [ text "Close" ] ]
            :: groups
        )


rowsIn : Keys.Scope -> List Keys.Row
rowsIn scope =
    List.filter (\row -> row.scope == scope) Keys.table


keyGroup : String -> List Keys.Row -> Html msg
keyGroup heading rows =
    div [ attribute "data-part" "group" ]
        (h3 [] [ text heading ] :: List.map keyRow rows)


keyRow : Keys.Row -> Html msg
keyRow row =
    div [ attribute "data-part" "row" ]
        (keyRowCaps row ++ [ text (" " ++ row.meaning) ])


keyRowCaps : Keys.Row -> List (Html msg)
keyRowCaps row =
    case ( row.shown, row.keys ) of
        ( Keys.Range, first :: rest ) ->
            [ keycap first
            , text "to"
            , keycap (List.foldl (\key _ -> key) first rest)
            ]

        _ ->
            row.keys
                |> List.map keycap
                |> List.intersperse (text ", ")


{-| The bar fixed at the top of the window: the page's heading, the tabs, the
keys hint when asked for, the start button, the Report button and the Reports
button.
-}
bar : { tabs : Html msg, hint : Bool, start : Html msg, onReport : msg, reports : Html msg } -> Html msg
bar config =
    div [ id "bar", attribute "data-piece" "bar", attribute "data-state" "default" ]
        [ h1 [] [ text "Docket" ]
        , config.tabs
        , if config.hint then
            keysHint

          else
            text ""
        , config.start
        , Reporter.reportButton { onOpen = config.onReport }
        , config.reports
        ]


{-| The button that opens the start form, marked while a start waits out of
sight.
-}
startButton : { unsent : Bool, onOpen : msg } -> Html msg
startButton config =
    button
        [ id "start-button"
        , class "start-button"
        , attribute "data-piece" "start-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        (text "Start a session"
            :: (if config.unsent then
                    [ span [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ] ]

                else
                    []
               )
        )


{-| The form that starts a session: a project, a mode and a first prompt. While
its start waits for docket nothing on it can be changed or sent.

A form on beads names their project instead of offering a choice, and with no
bead left cannot be sent. Each held refused start has a line.

-}
startBox :
    { projects : Result String (List String)
    , project : String
    , mode : String
    , prompt : String
    , beads : Maybe (List String)
    , waiting : Bool
    , refused : Maybe String
    , held : List { project : String, why : String }
    , onProject : String -> msg
    , onMode : String -> msg
    , onPrompt : String -> msg
    , onSubmit : msg
    , onClose : msg
    }
    -> Html msg
startBox config =
    let
        choice : List (Html.Attribute msg) -> String -> String -> (String -> msg) -> String -> Html msg
        choice extra group chosen onPick option =
            label []
                [ input
                    ([ type_ "radio"
                     , name group
                     , value option
                     , checked (option == chosen)
                     , disabled config.waiting
                     , onClick (onPick option)
                     ]
                        ++ extra
                    )
                    []
                , text option
                ]

        firstField : Bool -> List (Html.Attribute msg)
        firstField isFirst =
            if isFirst then
                [ id "start-first-field" ]

            else
                []
    in
    div
        [ id "start-box"
        , class "start-box"
        , attribute "data-piece" "start-box"
        , attribute "data-state" "default"

        -- A waiting form has no field to focus and takes the focus itself.
        , tabindex -1
        ]
        ([ fieldset []
            (legend [] [ text "Project" ]
                :: (if config.beads == Nothing then
                        projectChoices (choice (firstField True)) (choice []) config

                    else
                        [ div [ attribute "data-part" "project" ] [ text config.project ] ]
                   )
            )
         , fieldset []
            (legend [] [ text "Mode" ]
                :: List.indexedMap
                    (\index -> choice (firstField (index == 0 && config.beads /= Nothing)) "start-mode" config.mode config.onMode)
                    [ "auto", "bypassPermissions" ]
            )
         , textarea
            [ id "start-prompt"
            , attribute "aria-label" "First prompt"
            , placeholder "First prompt"
            , value config.prompt
            , disabled config.waiting
            , onInput config.onPrompt
            ]
            []
         , button [ id "start-submit", attribute "data-part" "submit", disabled (config.waiting || config.beads == Just []), onClick config.onSubmit ] [ text "Start" ]
         , button [ id "start-close", attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
         , if config.waiting then
            div [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ]

           else
            text ""
         , case config.refused of
            Just why ->
                div [ attribute "data-part" "refused", class "refused" ] [ text why ]

            Nothing ->
                text ""
         ]
            ++ List.map
                (\held -> div [ attribute "data-part" "held", class "refused" ] [ text ("A start in " ++ held.project ++ " was refused: " ++ held.why) ])
                config.held
        )


{-| The start form's project choices, the first drawn by first, and why there are
none to choose from.
-}
projectChoices :
    (String -> String -> (String -> msg) -> String -> Html msg)
    -> (String -> String -> (String -> msg) -> String -> Html msg)
    ->
        { a
            | projects : Result String (List String)
            , project : String
            , waiting : Bool
            , onProject : String -> msg
        }
    -> List (Html msg)
projectChoices first rest config =
    let
        listed : List String
        listed =
            Result.withDefault [] config.projects

        -- A waiting start shows its project even when the list does not.
        offered : List String
        offered =
            if config.waiting && not (List.member config.project listed) then
                listed ++ [ config.project ]

            else
                listed
    in
    List.indexedMap
        (\index ->
            (if index == 0 then
                first

             else
                rest
            )
                "start-project"
                config.project
                config.onProject
        )
        offered
        ++ (case config.projects of
                Ok _ ->
                    []

                Err why ->
                    [ div [ class "refused" ] [ text why ] ]
           )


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

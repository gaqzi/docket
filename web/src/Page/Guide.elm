module Page.Guide exposing (view)

{-| The style guide: every component drawn in each of its states, on a page of
its own.
-}

import Backlog.BacklogSection as BacklogSection
import Backlog.HoldingList as HoldingList
import Backlog.SlotsLine as SlotsLine
import Connection.Connection as Connection
import Feed.FeedSection as FeedSection
import Html exposing (Html, div, figcaption, figure, h1, h3, span, text)
import Html.Attributes exposing (attribute, class, style)
import Html.Events exposing (onSubmit)
import Json.Decode as Decode
import Kit.Controls as Controls
import Kit.RichText as RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Kit.RichView as RichView
import Page.BeadTitles as BeadTitles
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import Sessions.StartForm as StartForm
import Set exposing (Set)
import State.Changes.StartModel as StartModel
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import State.Snapshot.Bead exposing (Bead)
import State.Snapshot.FileContent as FileContent
import State.Snapshot.Trends as Trends
import Threads.CardView as CardView exposing (Answer(..), Place(..))
import Threads.LostThread as LostThread
import Threads.StackView as StackView exposing (Activity(..))
import Threads.ThreadCard exposing (SessionOver(..))
import Time
import Trends.TrendsSection as TrendsSection
import Work.SchedulerRuns as SchedulerRuns
import Work.WorkSection as WorkSection


{-| The style guide. Every message its components could send is the given one,
so the guide never changes the model.
-}
view : msg -> Html msg
view noop =
    div [ class "guide" ]
        [ h1 [] [ text "Style guide" ]
        , h3 [] [ text "Card" ]
        , div [ class "samples" ] (cardSamples noop)
        , h3 [] [ text "Stack" ]
        , div [ class "samples" ] (stackSamples noop)
        , h3 [] [ text "Send" ]
        , div [ class "samples" ]
            [ captioned "with answers" (StackView.send { answered = 1, sending = Nothing, refused = Nothing, onSend = noop })
            , captioned "nothing answered" (StackView.send { answered = 0, sending = Nothing, refused = Nothing, onSend = noop })
            , captioned "sending answers" (StackView.send { answered = 2, sending = Just 2, refused = Nothing, onSend = noop })
            , captioned "send refused" (StackView.send { answered = 1, sending = Nothing, refused = Just "docket is stopping", onSend = noop })
            ]
        , h3 [] [ text "Board" ]
        , div [ class "samples samples-wide" ]
            [ captioned "default"
                (StackView.board
                    { project = "docket"
                    , stacks = [ ( "a", sampleStack noop Inactive Nothing ), ( "b", sampleStack noop Active Nothing ) ]
                    }
                )
            , captioned "removed" (removedBoard { unsent = False, refused = Nothing })
            , captioned "removed, not sent yet" (removedBoard { unsent = True, refused = Nothing })
            , captioned "remove refused" (removedBoard { unsent = False, refused = Just "docket is stopping" })
            ]
        , h3 [] [ text "Lanes" ]
        , div [ class "samples-wide" ]
            [ captioned "two projects"
                (StackView.lanes
                    [ ( "docket", StackView.board { project = "docket", stacks = [ ( "a", sampleStack noop Active Nothing ) ] } )
                    , ( "shop", StackView.board { project = "shop", stacks = [ ( "a", sampleStack noop Inactive Nothing ) ] } )
                    ]
                )
            ]
        , h3 [] [ text "Masthead" ]
        , div [ class "samples" ]
            [ captioned "masthead" (TopBar.masthead (Just sampleCounts))
            , captioned "notifications off" (sampleNotifying (TopBar.Offered { on = False, refused = Nothing, onPress = noop }))
            , captioned "notifications on" (sampleNotifying (TopBar.Offered { on = True, refused = Nothing, onPress = noop }))
            , captioned "notifications refused" (sampleNotifying (TopBar.Offered { on = False, refused = Just "docket is stopping", onPress = noop }))
            , captioned "notifications blocked" (sampleNotifying TopBar.Blocked)
            ]
        , h3 [] [ text "Bar" ]
        , div [ class "samples samples-wide" ]
            [ captioned "bar" (sampleBar noop { waiting = Just 3, blocked = 1, idle = 1, ready = Just 12, unread = 2, unhandled = 2 })
            , captioned "bar, no counts" (sampleBar noop { waiting = Nothing, blocked = 0, idle = 0, ready = Nothing, unread = 0, unhandled = 0 })
            ]
        , h3 [] [ text "Reporter" ]
        , div [ class "samples" ]
            [ captioned "Report button" (flowing (Reporter.reportButton { onOpen = noop }))
            , captioned "keys hint" (flowing KeyList.keysHint)
            , captioned "empty" (flowing (sampleReportBox noop "" [] (text "")))
            , captioned "with text" (flowing (sampleReportBox noop "The Send button is hidden" [] (text "")))
            , captioned "not filed" (flowing (sampleReportBox noop "" [] (sampleUnsent noop)))
            , captioned "Filed r1" (flowing (TopBar.notice "Filed r1"))
            , captioned "newer version" (flowing (TopBar.reloadBar { onReload = noop }))
            , captioned "with files" (flowing (sampleReportBox noop "" [ "screen.png", "server.log" ] (text "")))
            , captioned "not filed, box with text" (flowing (sampleReportBox noop "The Send button is hidden" [] (sampleRefusedReport noop)))
            , captioned "reports list" (flowing (sampleReportList noop))
            , captioned "reports list, empty" (flowing (Reporter.reportList { unhandled = [], inBead = [], links = sampleLinks noop, onClose = noop }))
            ]
        , h3 [] [ text "Start form" ]
        , div [ class "samples" ] (startSamples noop)
        , h3 [] [ text "Keycap" ]
        , div [ class "samples" ] [ captioned "keycap" (Controls.keycap "a") ]
        , h3 [] [ text "Key list" ]
        , div [ class "samples" ]
            [ captioned "key list" (flowing (KeyList.keyList { onClose = noop }))
            , captioned "key list, no threads" (flowing (KeyList.threadlessKeyList { onClose = noop, beads = False }))
            , captioned "key list, beads" (flowing (KeyList.threadlessKeyList { onClose = noop, beads = True }))
            ]
        , h3 [] [ text "Bead panel" ]
        , div [ class "samples" ]
            [ captioned "bead shown" (flowing (Modals.beadPanel { id = "sh-12", content = Modals.BeadShown sampleBead, onClose = noop }))
            , captioned "bead error" (flowing (Modals.beadPanel { id = "sh-99", content = Modals.BeadFailed "sh-99 was not found in /work/shop", onClose = noop }))
            , captioned "bead title" (flowing (BeadTitles.beadTitle { anchor = Nothing, content = BeadTitles.TitleShown sampleBead.title }))
            , captioned "bead title error" (flowing (BeadTitles.beadTitle { anchor = Nothing, content = BeadTitles.TitleFailed "sh-99 was not found in /work/shop" }))
            , captioned "file shown" (flowing (Modals.filePanel { path = "notes.txt", content = FileContent.FileShown "package cart\n\n// Carts are kept a day.\n", line = Just 3, onClose = noop }))
            , captioned "file error" (flowing (Modals.filePanel { path = "web/gone.go", content = FileContent.FileFailed "web/gone.go was not found in /work/shop", line = Nothing, onClose = noop }))
            , captioned "scheduler off" (flowing (BacklogSection.schedulerSwitch { on = False, next = Nothing, slots = Nothing, line = Nothing, unsent = False, refused = Nothing, onPress = \_ -> noop }))
            , captioned "scheduler on" (flowing (BacklogSection.schedulerSwitch { on = True, next = Nothing, slots = Nothing, line = Nothing, unsent = False, refused = Nothing, onPress = \_ -> noop }))
            , captioned "file image" (flowing (Modals.filePanel { path = "img/cart.png", content = FileContent.FileImage "image/gif" "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", line = Nothing, onClose = noop }))
            , captioned "file coloured" (flowing (Modals.filePanel { path = "web/cart.go", content = FileContent.FileColoured "package cart\n\n// Carts are kept a day.\n" [ { class = "kn", text = "package" }, { class = "w", text = " " }, { class = "nx", text = "cart" }, { class = "w", text = "\n\n" }, { class = "c1", text = "// Carts are kept a day." }, { class = "w", text = "\n" } ], line = Just 3, onClose = noop }))
            , captioned "withdrawn while typing" (flowing (LostThread.dialog { question = "Which host?", typed = "the old host", sent = False, onClose = noop }))
            , captioned "sent while typing" (flowing (LostThread.dialog { question = "Which host?", typed = "", sent = True, onClose = noop }))
            , captioned "bead loading" (flowing (Modals.beadPanel { id = "sh-12", content = Modals.BeadLoading, onClose = noop }))
            , captioned "file loading" (flowing (Modals.filePanel { path = "notes.txt", content = FileContent.FileLoading, line = Nothing, onClose = noop }))
            , captioned "bead, every text" (flowing (Modals.beadPanel { id = "sh-12", content = Modals.BeadShown sampleFullBead, onClose = noop }))
            ]
        , h3 [] [ text "Started stack" ]
        , div [ class "samples" ] (startedSamples noop)
        , h3 [] [ text "Work" ]
        , div [ class "samples" ] (captioned "tree" (flowing (sampleWorkTree noop)) :: workSamples noop)
        , h3 [] [ text "Feed" ]
        , div [ class "samples-wide" ]
            [ captioned "feed" (sampleFeed noop)
            , captioned "feed, nothing to read" (FeedSection.feed [])
            ]
        , h3 [] [ text "Trends" ]
        , div [ class "samples-wide" ] (trendsSamples noop)
        , h3 [] [ text "Backlog" ]
        , div [ class "samples samples-wide" ] (backlogSamples noop)
        , h3 [] [ text "Rendered text" ]
        , div [ class "samples" ] [ captioned "markdown" (flowing (RichView.richText { prefixes = [ "dk" ], onBead = \_ -> noop, onBeadHover = \_ _ -> noop, onBeadLeave = noop, project = "/work/shop", onFile = \_ _ -> noop, linkFiles = True } renderedSample)) ]
        , h3 [] [ text "Colours" ]
        , div [ class "palette" ] (List.map viewSwatch palette)
        , h3 [] [ text "Connection line" ]
        , div [ class "samples" ]
            [ captioned "no connection"
                (flowing (TopBar.syncLine { message = "No connection since 15:34: the board may be out of date.", onReload = Just noop }))
            , captioned "changes not sent"
                (flowing (TopBar.syncLine { message = "Sending 2 changes…", onReload = Nothing }))
            ]
        ]


cardSamples : msg -> List (Html msg)
cardSamples noop =
    let
        base : CardView.CardConfig msg
        base =
            sampleCardConfig noop

        unmarked : { unsent : Bool, sending : Bool, locked : Bool, refused : Maybe String }
        unmarked =
            { unsent = False, sending = False, locked = False, refused = Nothing }

        quoting : String -> CardView.Earlier -> Html msg
        quoting earlierId content =
            CardView.card
                { base
                    | card = { sampleCard | follows = Just { card = earlierId, question = "Which database?", answer = "SQLite" } }
                    , earlier = { content = content, onPress = noop }
                }
    in
    [ captioned "open" (CardView.card { base | card = { sampleCard | kind = "security" } })
    , captioned "answered, picked" (CardView.card { base | answer = Picked "9090" })
    , captioned "answered, typed" (CardView.card { base | answer = Typed "7070" })
    , captioned "parked" (CardView.card { base | answer = Parked })
    , captioned "details closed" (CardView.card base)
    , captioned "details open" (CardView.card { base | details = \_ -> True })
    , captioned "focused" (CardView.card { base | place = Focused })
    , captioned "typing" (flowing (CardView.card { base | place = Typing "Retry twice, then flag" }))
    , captioned "start here" (CardView.card { base | place = StartHere })
    , captioned "not sent yet" (CardView.notedCard { unmarked | unsent = True } base)
    , captioned "sending" (CardView.notedCard { unmarked | unsent = True, sending = True, locked = True } base)
    , captioned "change refused" (CardView.notedCard { unmarked | refused = Just "docket is stopping" } base)
    , captioned "quote" (quoting "" CardView.EarlierShort)
    , captioned "quote, folded" (quoting "earlier" CardView.EarlierShort)
    , captioned "quote, loading" (quoting "earlier" CardView.EarlierLoading)
    , captioned "quote, refused" (quoting "earlier" (CardView.EarlierRefused "docket is stopping"))
    , captioned "quote, open" (quoting "earlier" (CardView.EarlierShown sampleEarlierCard))
    , captioned "option details"
        (CardView.card { base | card = { sampleCard | details = [ sampleOptionDetail ] }, optionDetails = Just "8080" })
    , captioned "parked, focused" (CardView.card { base | answer = Parked, place = Focused })
    , captioned "answered, focused" (CardView.card { base | answer = Typed "7070", place = Focused })
    ]


stackSamples : msg -> List (Html msg)
stackSamples noop =
    let
        base : StackView.StackConfig msg
        base =
            sampleStackConfig noop Inactive Nothing

        source : StackView.Source msg
        source =
            sampleSource noop

        briefed : Bool -> Html msg
        briefed folded =
            StackView.stack
                { base
                    | sources =
                        [ ( "story-1"
                          , Just
                                { source
                                    | title = Just "Ship the cart"
                                    , briefing =
                                        [ Paragraph [ Text "Waiting on the port choice" ]
                                        , Paragraph [ Text "The cart cannot start without it." ]
                                        ]
                                    , folded = folded
                                }
                          )
                        ]
                }
    in
    [ captioned "inactive" (StackView.stack base)
    , captioned "active" (sampleStack noop Active Nothing)
    , captioned "waiting" (sampleStack noop Inactive (Just sampleWaiting))
    , captioned "waiting, long message" (sampleStack noop Inactive (Just sampleLongWaiting))
    , captioned "briefing folded" (briefed True)
    , captioned "briefing open" (briefed False)
    , captioned "briefing active"
        (StackView.stack
            { base
                | activity = Active
                , sources = [ ( "story-1", Just { source | stop = Just { id = "guide-briefing", active = True } } ) ]
            }
        )
    , captioned "topic"
        (StackView.stack
            { base
                | sources =
                    [ ( "story-1", Just { source | topic = Just "sh-3: Ship the cart", indented = True, cards = List.take 1 source.cards } )
                    , ( "story-2", Just { source | name = "story-2", indented = True, cards = List.take 1 (List.drop 1 source.cards) } )
                    , ( "story-3", Just { source | name = "story-3", cards = List.drop 2 source.cards } )
                    ]
            }
        )
    , captioned "follow-up"
        (StackView.stack
            { base
                | sources =
                    [ ( "story-1", Just { source | cards = List.take 1 source.cards } )
                    , ( "story-2", Just { source | name = "story-2", followUp = True, cards = List.take 1 (List.drop 1 source.cards) } )
                    , ( "story-1-again", Just { source | repeated = True, cards = List.drop 2 source.cards } )
                    ]
            }
        )
    , captioned "waiting, open" (StackView.stack { base | waiting = Just sampleLongWaiting, waitingOpen = True })
    ]


{-| A project whose only session was removed, its line in the place of the stack.
-}
removedBoard : { unsent : Bool, refused : Maybe String } -> Html msg
removedBoard { unsent, refused } =
    StackView.board
        { project = "docket"
        , stacks = [ ( "a", Removing.removedLine { name = "session-a", unsent = unsent, refused = refused } ) ]
        }


sampleCounts : { stacks : Int, open : Int, answered : Int, parked : Int }
sampleCounts =
    { stacks = 2, open = 2, answered = 2, parked = 1 }


sampleNotifying : TopBar.Notifying msg -> Html msg
sampleNotifying word =
    TopBar.notifyingMasthead (Just sampleCounts) word


sampleBar : msg -> { waiting : Maybe Int, blocked : Int, idle : Int, ready : Maybe Int, unread : Int, unhandled : Int } -> Html msg
sampleBar noop { waiting, blocked, idle, ready, unread, unhandled } =
    flowing
        (TopBar.bar
            { tabs = TopBar.tabs { current = "board", waiting = waiting, blocked = blocked, idle = idle, ready = ready, unread = unread, onOpen = \_ -> noop }
            , hint = KeyList.keysHint
            , start = StartForm.startButton { unsent = False, onOpen = noop }
            , report = Reporter.reportButton { onOpen = noop }
            , reports = Reporter.reportsButton { unhandled = unhandled, onPress = noop }
            }
        )


startSamples : msg -> List (Html msg)
startSamples noop =
    let
        base : StartBox msg
        base =
            sampleStartBox noop

        -- Each sample has a form of its own because radio buttons with the
        -- same name share one choice outside a form, and onSubmit keeps the
        -- buttons from loading the page.
        form : StartBox msg -> Html msg
        form config =
            flowing (Html.form [ onSubmit noop ] [ StartForm.startBox config ])

        onBeads : List String -> Html msg
        onBeads beads =
            form { base | project = "shop", beads = Just beads }
    in
    [ captioned "start button, not sent yet" (flowing (StartForm.startButton { unsent = True, onOpen = noop }))
    , captioned "start form" (form base)
    , captioned "start form, not sent yet" (form { base | waiting = True })
    , captioned "start form, kept as it was" (form { base | kept = True })
    , captioned "start form, refused" (form { base | refused = Just "docket is stopping" })
    , captioned "start form, no projects" (form { base | projects = Err "docket is stopping", project = "" })
    , captioned "start form, on beads" (onBeads [ "dk-12" ])
    , captioned "start form, no bead left" (onBeads [])
    , captioned "start form, earlier start refused" (form { base | held = [ { project = "shop", why = "docket is stopping" } ] })
    , captioned "start form, Advanced open" (form { base | advanced = True })
    , captioned "start form, without direnv" (form { base | withoutDirenv = True })
    ]


{-| What StartForm.startBox draws a start form from.
-}
type alias StartBox msg =
    { projects : Result String (List String)
    , project : String
    , mode : String
    , startModel : String
    , prompt : String
    , advanced : Bool
    , withoutDirenv : Bool
    , beads : Maybe (List String)
    , waiting : Bool
    , kept : Bool
    , refused : Maybe String
    , held : List { project : String, why : String }
    , onProject : String -> msg
    , onMode : String -> msg
    , onModel : String -> msg
    , onPrompt : String -> msg
    , onPreset : String -> msg
    , onAdvanced : msg
    , onWithoutDirenv : Bool -> msg
    , onSubmit : msg
    , onClose : msg
    }


{-| A start form that offers two projects, with nothing sent or refused. A
sample sets what differs.
-}
sampleStartBox : msg -> StartBox msg
sampleStartBox noop =
    { projects = Ok [ "docket", "shop" ]
    , project = "docket"
    , mode = "auto"
    , startModel = StartModel.chosenAtFirst
    , prompt = "Fix the fonts"
    , advanced = False
    , withoutDirenv = False
    , beads = Nothing
    , waiting = False
    , kept = False
    , refused = Nothing
    , held = []
    , onProject = \_ -> noop
    , onMode = \_ -> noop
    , onModel = \_ -> noop
    , onPrompt = \_ -> noop
    , onPreset = \_ -> noop
    , onAdvanced = noop
    , onWithoutDirenv = \_ -> noop
    , onSubmit = noop
    , onClose = noop
    }


backlogSamples : msg -> List (Html msg)
backlogSamples noop =
    let
        base : Listing
        base =
            { beads = sampleBeads
            , above = Set.empty
            , searching = False
            , error = Nothing
            , readyError = Nothing
            , cannotStartOutside = Nothing
            , count = "11 beads, 1 ready"
            , folded = False
            }

        project : String -> Listing -> Html msg
        project caption listing =
            captioned caption (sampleBacklogProject noop listing)

        scheduler : Bool -> Maybe String -> Html msg
        scheduler unsent refused =
            BacklogSection.schedulerSwitch { on = False, next = Nothing, slots = Nothing, line = Nothing, unsent = unsent, refused = refused, onPress = \_ -> noop }

        slots : String -> Bool -> Maybe { why : String, holds : Int } -> Html msg
        slots number unsent refused =
            BacklogSection.slotsField { number = number, cores = 16, unsent = unsent, refused = refused, onType = \_ -> noop, onSet = \_ -> noop }

        slotsLine : Snapshot.Held -> Html msg
        slotsLine held =
            BacklogSection.schedulerSwitch
                { on = True
                , next = Nothing
                , slots = Nothing
                , line = SlotsLine.words { on = True } { number = 8, cores = 16, taken = Just 5, held = Just held }
                , unsent = False
                , refused = Nothing
                , onPress = \_ -> noop
                }

        selection : Int -> Html msg
        selection count =
            BacklogSection.selectionButton { count = count, onStart = noop }
    in
    [ captioned "scheduler, not sent yet" (scheduler True Nothing)
    , captioned "scheduler refused" (scheduler False (Just "docket is stopping"))
    , captioned "scheduler on, with the next bead"
        (BacklogSection.schedulerSwitch { on = True, next = Just { id = "sh-14", title = "Icons" }, slots = Nothing, line = Nothing, unsent = False, refused = Nothing, onPress = \_ -> noop })
    , captioned "slots taken, with what keeps the free ones empty" (slotsLine (Snapshot.Counted sampleHeld))
    , captioned "slots taken, after a pass that stopped early" (slotsLine (Snapshot.Stopped "rex could not list the windows of session docket: no server running"))
    , captioned "slots" (slots "3" False Nothing)
    , captioned "slots, not sent yet" (slots "3" True Nothing)
    , captioned "slots, not applied" (slots "17" False (Just { why = "a whole number from 0 to 16", holds = 3 }))
    , captioned "find by label" (BacklogSection.findField { words = "cart", onType = \_ -> noop })
    , captioned "nothing found" (BacklogSection.nothingFound "cart")
    , captioned "nothing selected" (selection 0)
    , captioned "selected" (flowing (selection 2))
    , captioned "holding list" (sampleHolding noop [ "shop" ] [ ( "shop", "sh-1", 2 ), ( "shop", "sh-2", 1 ), ( "shop", "sh-3", 0 ) ] [] [])
    , captioned "holding list, more than one project, not all read"
        (sampleHolding noop [ "shop", "docs", "tools" ] [ ( "shop", "sh-1", 2 ), ( "docs", "do-4", 1 ) ] [ "tools" ] [])
    , captioned "holding list, nothing held" (sampleHolding noop [ "shop" ] [] [] [])
    , captioned "holding list, unfolded" (sampleHolding noop [ "shop" ] [ ( "shop", "sh-1", 2 ) ] [] [ "sh-1" ])
    , project "backlog project" base
    , project "backlog project, folded" { base | beads = [ sampleEpic, sampleEpicBead, sampleLooseBead ], count = "3 beads, 1 ready", folded = True }
    , project "backlog project, no beads" { base | beads = [], count = "no beads" }
    , project "backlog project, failed" { base | beads = [], error = Just "docket is stopping", count = "beads not listed" }
    , project "backlog project, ready not read"
        { base | beads = [ sampleLooseBead ], readyError = Just "docket is stopping", count = "1 bead" }
    , project "backlog project, cannot start"
        { base | beads = [ sampleLooseBead ], cannotStartOutside = Just "/work/", count = "1 bead" }
    , project "backlog project, searching"
        { base
            | beads = [ sampleEpic, sampleEpicBead ]
            , above = Set.singleton sampleEpic.id
            , searching = True
            , count = "1 of 11 beads"
        }
    ]


{-| The list of what holds the backlog back over the projects named, with an
entry of each project, id and number behind, a project of unread not read, and
the entry of an id in open unfolded. The rows of an entry hang in one chain.
The entries sh-1 and sh-3 have a standing, the others none.
-}
sampleHolding : msg -> List String -> List ( String, String, Int ) -> List String -> List String -> Html msg
sampleHolding noop names entries unread open =
    let
        project : String -> Backlog.Project
        project name =
            { project = "/work/" ++ name
            , name = name
            , startAs = Nothing
            , beads = []
            , error =
                if List.member name unread then
                    Just "docket is stopping"

                else
                    Nothing
            , readyError = Nothing
            }

        entry : ( String, String, Int ) -> Backlog.Entry
        entry ( name, beadId, behind ) =
            { project = "/work/" ++ name
            , id = beadId
            , title = "Icons"
            , standing =
                case beadId of
                    "sh-1" ->
                        Just { state = "stuck", reason = "blocked by hand" }

                    "sh-3" ->
                        Just { state = "stuck", reason = "awaits your use" }

                    _ ->
                        Nothing
            , behind =
                List.map
                    (\n ->
                        { id = beadId ++ "." ++ String.fromInt n
                        , title = "Draw them"
                        , under =
                            if n == 1 then
                                beadId

                            else
                                beadId ++ "." ++ String.fromInt (n - 1)
                        }
                    )
                    (List.range 1 behind)
            }
    in
    HoldingList.view
        { projects = List.map project names
        , holding = Just (List.map entry entries)
        , unfolded =
            entries
                |> List.filter (\( _, beadId, _ ) -> List.member beadId open)
                |> List.map (\( name, beadId, _ ) -> { project = "/work/" ++ name, id = beadId })
        , onToggle = \_ -> noop
        , onBead = \_ _ -> noop
        , onBeadHover = \_ _ _ -> noop
        , onBeadLeave = noop
        }
        |> Maybe.withDefault (text "")


{-| What one backlog project sample differs from another in.
-}
type alias Listing =
    { beads : List Backlog.Item
    , above : Set String
    , searching : Bool
    , error : Maybe String
    , readyError : Maybe String
    , cannotStartOutside : Maybe String
    , count : String
    , folded : Bool
    }


{-| The project shop. What is ticked, focused, unsent, refused and worked on goes
by the bead's id, so only a listing with that bead shows it.
-}
sampleBacklogProject : msg -> Listing -> Html msg
sampleBacklogProject noop listing =
    BacklogSection.backlogProject
        { name = "shop"
        , beads = listing.beads
        , above = listing.above
        , searching = listing.searching
        , error = listing.error
        , readyError = listing.readyError
        , cannotStartOutside = listing.cannotStartOutside
        , count = listing.count
        , folded = listing.folded
        , onToggle = noop
        , rowId = \beadId -> "guide-bead-" ++ beadId
        , marksOf =
            \beadId ->
                { focused = beadId == "sh-5"
                , choosing = beadId == "sh-5"
                , unsent = beadId == "sh-3"
                , refused =
                    if beadId == "sh-4" then
                        Just "docket is stopping"

                    else
                        Nothing
                }
        , tickOf =
            \beadId ->
                { ticked = beadId == "sh-3"
                , disabled = listing.cannotStartOutside /= Nothing || beadId == "sh-6" || beadId == "sh 7"
                , unsendable = beadId == "sh 7"
                }
        , onTick = \_ -> noop
        , onBead = \_ -> noop
        , onBeadHover = \_ _ -> noop
        , onBeadLeave = noop
        , onFocus = \_ -> noop
        , onOpenChoices = \_ -> noop
        , onChoose = \_ _ -> noop
        , sessionOf =
            \beadId ->
                if beadId == "sh-4" then
                    Just { label = "Shop dispatch", onPress = noop }

                else
                    Nothing
        }


{-| Three epics, one with a bead that has a bead under it and one whose only bead
awaits use, and beads under no epic.
-}
sampleBeads : List Backlog.Item
sampleBeads =
    [ sampleEpic
    , sampleEpicBead
    , { sampleLooseBead | id = "sh-10", title = "Empty the cart", parent = Just sampleEpic.id }
    , { sampleLooseBead | id = "sh-4", title = "Sum the rows", status = "in_progress", parent = Just "sh-3" }
    , { sampleEpic | id = "sh-2", title = "Fonts" }
    , { sampleEpic | id = "sh-11", title = "Checkout" }
    , { sampleLooseBead | id = "sh-13", title = "Pay by card", status = "in_progress", parent = Just "sh-11", labels = [ "awaiting-use" ] }
    , { sampleLooseBead | id = "sh-5", labels = [ "triage", "needs-definition", "awaiting-use" ] }
    , { sampleLooseBead | id = "sh-6", title = "Wait for the designer", kind = "gate" }
    , { sampleLooseBead | id = "sh 7", title = "Imported by hand", kind = "bug" }
    , { sampleLooseBead | id = "sh-8", title = "Tidy the footer", kind = "chore" }
    ]


sampleEpic : Backlog.Item
sampleEpic =
    { id = "sh-1"
    , title = "Cart"
    , status = "open"
    , priority = 1
    , kind = "epic"
    , parent = Nothing
    , labels = []
    , ready = False
    }


sampleEpicBead : Backlog.Item
sampleEpicBead =
    { sampleLooseBead | id = "sh-3", title = "Show the cart total", parent = Just sampleEpic.id, ready = True }


sampleLooseBead : Backlog.Item
sampleLooseBead =
    { id = "sh-9"
    , title = "Fix the fonts"
    , status = "open"
    , priority = 2
    , kind = "task"
    , parent = Nothing
    , labels = []
    , ready = False
    }


sampleCard : Snapshot.Card
sampleCard =
    { id = "sample"
    , source = "story-1"
    , briefing = ""
    , briefingDoc = []
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = [ { title = "Today", body = "We use 4747.", bodyDoc = RichText.fromText "We use 4747.", option = Nothing } ]
    , status = Snapshot.Open
    , answer = ""
    , kind = ""
    , follows = Nothing
    , topic = ""
    }


sampleEarlierCard : Snapshot.Card
sampleEarlierCard =
    { sampleCard
        | id = "earlier"
        , question = "Which database?"
        , briefingDoc = RichText.fromText "The cart has to be kept somewhere."
        , options = [ "SQLite", "Postgres" ]
        , recommendation = "Use SQLite"
        , why = "It needs no server."
        , whyDoc = RichText.fromText "It needs no server."
        , details = [ { title = "Backups", body = "The file is copied each night.", bodyDoc = RichText.fromText "The file is copied each night.", option = Nothing } ]
    }


sampleOptionDetail : Snapshot.Detail
sampleOptionDetail =
    { title = "Who uses it"
    , body = "The old server listened there."
    , bodyDoc = RichText.fromText "The old server listened there."
    , option = Just "8080"
    }


sampleBead : Bead
sampleBead =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day.\nA reload keeps the cart."
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = [ "area:cart", "ready:dispatch", "triage" ]
    }


sampleFullBead : Bead
sampleFullBead =
    { sampleBead
        | description = Just "Carts are kept a day."
        , design = Just "The server keeps the cart."
        , acceptanceCriteria = Just "A reload keeps the cart."
        , notes = Just "The owner picked one day."
    }


sampleWaiting : Snapshot.Waiting
sampleWaiting =
    { waitingFor = "permission prompt"
    , message = "I'll run the **migration** now."
    , messageDoc = [ Paragraph [ Text "I'll run the ", Strong [ Text "migration" ], Text " now." ] ]
    }


sampleLongWaiting : Snapshot.Waiting
sampleLongWaiting =
    { waitingFor = "permission prompt"
    , message = "I'll run the **migration** now.\n\nThen the tests."
    , messageDoc = sampleWaiting.messageDoc ++ [ Paragraph [ Text "Then the tests." ] ]
    }


sampleStack : msg -> Activity -> Maybe Snapshot.Waiting -> Html msg
sampleStack noop activity waiting =
    StackView.stack (sampleStackConfig noop activity waiting)


startedSamples : msg -> List (Html msg)
startedSamples noop =
    let
        base : Started msg
        base =
            { prompt = "Fix the fonts"
            , promptOpen = False
            , scheduledFor = Nothing
            , landing = False
            , over = Nothing
            , asking = False
            }

        long : Started msg
        long =
            { base | prompt = "Fix the fonts\n\nStart with the headings" }

        replaced : Maybe msg -> Started msg
        replaced follow =
            { base | over = Just (ReplacedBy { successor = "session-b", follow = follow }) }

        sample : String -> Started msg -> Html msg
        sample caption started =
            captioned caption (sampleStartedStack noop started)
    in
    [ sample "started, short prompt" base
    , sample "started, folded prompt" long
    , sample "started, open prompt" { long | promptOpen = True }
    , sample "started by the scheduler" { base | scheduledFor = Just "dk-12" }
    , sample "started, landing" { base | landing = True }
    , sample "ended" { base | over = Just Ended }
    , sample "replaced" (replaced (Just noop))
    , sample "replaced, nowhere to go" (replaced Nothing)
    , sample "remove asked" { base | asking = True }
    ]


{-| What one started stack sample differs from another in.
-}
type alias Started msg =
    { prompt : String
    , promptOpen : Bool
    , scheduledFor : Maybe String
    , landing : Bool
    , over : Maybe (SessionOver msg)
    , asking : Bool
    }


sampleStartedStack : msg -> Started msg -> Html msg
sampleStartedStack noop started =
    StackView.startedStack { text = started.prompt, open = started.promptOpen, onToggle = \_ -> noop }
        started.scheduledFor
        started.landing
        Nothing
        { name = "session-a", onRename = Nothing, box = Nothing, unsent = False, refused = Nothing }
        started.over
        { asking = started.asking, onRemove = noop, onYes = noop, onNo = noop }
        (sampleStackConfig noop Inactive Nothing)


sampleStackConfig : msg -> Activity -> Maybe Snapshot.Waiting -> StackView.StackConfig msg
sampleStackConfig noop activity waiting =
    { session = "session-a"
    , activity = activity
    , sources = [ ( "story-1", Just (sampleSource noop) ) ]
    , answered = 1
    , total = 3
    , sending = Nothing
    , refused = Nothing
    , onSend = noop
    , links = sampleLinks noop
    , onToggleBriefing = \_ _ -> noop
    , waiting = waiting
    , waitingOpen = False
    , onToggleWaiting = \_ -> noop
    }


sampleSource : msg -> StackView.Source msg
sampleSource noop =
    { name = "story-1"
    , set = "0"
    , title = Nothing
    , briefing = RichText.fromText "Waiting on the port choice"
    , stop = Nothing
    , folded = False
    , cards = List.indexedMap (\i a -> ( String.fromInt i, viewStackCard noop i a )) [ Picked "9090", Open, Open ]
    , topic = Nothing
    , indented = False
    , followUp = False
    , named = True
    , repeated = False
    }


sampleLinks : msg -> RichView.Links msg
sampleLinks noop =
    { prefixes = []
    , onBead = \_ -> noop
    , onBeadHover = \_ _ -> noop
    , onBeadLeave = noop
    , project = "/work/shop"
    , onFile = \_ _ -> noop
    , linkFiles = True
    }


viewStackCard : msg -> Int -> Answer -> Html msg
viewStackCard noop index answer =
    let
        base : CardView.CardConfig msg
        base =
            sampleCardConfig noop
    in
    CardView.card { base | position = index + 1, answer = answer }


sampleUnit : String -> String -> String -> Bool -> Snapshot.Unit
sampleUnit standing waitingOn until stopped =
    { unit = "dk-12"
    , project = "/work/shop"
    , title = "Show the cart total"
    , standing = standing
    , step = "writing the view"
    , waitingOn = waitingOn
    , until = until
    , why = "so the owner sees what they pay"
    , stopped = stopped
    , branch =
        if standing == "done" then
            "dk-12-cart-total"

        else
            ""
    , land =
        if standing == "done" then
            "Land dk-12 on main?"

        else
            ""
    , leftovers =
        if standing == "landed" then
            [ "worktree kept" ]

        else
            []
    , session = "s-1a2b3c4d5e"
    , sessionName = "Shop dispatch"
    , progress = Nothing
    }


{-| The Trends section with made-up stories, and without any.
-}
trendsSamples : msg -> List (Html msg)
trendsSamples noop =
    let
        initial : TrendsSection.State
        initial =
            TrendsSection.initial

        drawn : Bool -> Trends.Trends -> Html msg
        drawn allListed trends =
            let
                state : TrendsSection.State
                state =
                    { initial | allListed = allListed }
            in
            TrendsSection.viewTrends
                { toMsg = \_ -> noop
                , onBead = \_ _ -> noop
                , onBeadHover = \_ _ _ -> noop
                , onBeadLeave = noop
                , touch = False
                , onAddress = \_ -> noop
                , state = { state | held = Just { body = "", trends = trends } }
                }

        shown : Trends.Trends -> Html msg
        shown =
            drawn False

        opened : Trends.Trends -> Html msg
        opened =
            drawn True
    in
    [ captioned "trends" (shown sampleTrends)
    , captioned "trends, without any story" (shown { project = "", folder = "", projects = [], verdict = Nothing, day = Nothing, days = [], metrics = [], stories = [], discuss = Nothing, startAs = Nothing, workspace = "", standOut = [], behind = Nothing, builtAsOne = [], othersWorse = [], standOutFactor = 2 })
    , captioned "trends, of a project without any story" (shown { project = "gone", folder = "", projects = [ "shop", "site" ], verdict = Nothing, day = Nothing, days = [], metrics = [], stories = [], discuss = Nothing, startAs = Nothing, workspace = "", standOut = [], behind = Nothing, builtAsOne = [], othersWorse = [], standOutFactor = 2 })
    , captioned "trends, with few stories" (shown { sampleTrends | verdict = Just sampleFewStories })
    , captioned "trends, too early to tell" (shown { sampleTrends | verdict = Just sampleTooEarly })
    , captioned "trends, with all that stand out" (opened { sampleTrends | standOut = sampleStandOut })
    , captioned "trends, of a project no session can be started in" (shown { sampleTrends | startAs = Nothing })
    , captioned "trends, today so far" (shown { sampleTrends | day = Just { date = "2026-03-03", relative = "today", partial = True, before = Just "", after = Nothing } })
    , captioned "trends, of a day there is not"
        (TrendsSection.viewTrends
            { toMsg = \_ -> noop
            , onBead = \_ _ -> noop
            , onBeadHover = \_ _ _ -> noop
            , onBeadLeave = noop
            , touch = False
            , onAddress = \_ -> noop
            , state = { initial | noSuchDay = True }
            }
        )
    ]


{-| Six made-up stories that stand out, one more than the list has at first: the
first of them has a dot in the sample's chart of working time.
The id of "sh 7" is one docket can't send to a session.
-}
sampleStandOut : List Trends.Standout
sampleStandOut =
    let
        stands : String -> String -> Float -> Trends.Standout
        stands id title times =
            { id = id
            , title = title
            , by = "Working time"
            , times = times
            , numbers =
                [ { name = "Working time", unit = "minutes", value = 32 * times, usual = 32, over = True }
                , { name = "Agents' tokens", unit = "tokens", value = 9300000, usual = 9300000, over = False }
                ]
            , roles = []
            }
    in
    [ stands "sh-2" "Fix the totals" 2.5
    , stands "sh-5" "Move each shelf into a module of its own" 2.4
    , stands "sh-6" "Count the carts" 2.3
    , stands "sh 7" "Show what a cart holds" 2.3
    , stands "sh-8" "Say why a payment failed" 2.2
    , stands "sh-9" "Keep the order of the shelves" 2.1
    ]


{-| Three days of a made-up project, the second without a story.
-}
sampleTrends : Trends.Trends
sampleTrends =
    let
        story : String -> String -> String -> String -> List (Maybe Float) -> Trends.Story
        story id title day time values =
            { id = id, title = title, day = day, time = time, values = values }

        metric : String -> String -> Float -> Float -> Float -> Trends.Metric
        metric name unit low typical high =
            let
                spread : Trends.Spread
                spread =
                    { typical = typical
                    , middle = Just { from = (low + typical) / 2, to = (typical + high) / 2 }
                    , most = Just { from = low, to = high }
                    }
            in
            { name = name, unit = unit, spreads = [ Just spread, Nothing, Just spread ] }
    in
    { project = "shop"
    , folder = "/work/shop"
    , projects = [ "shop", "site" ]
    , verdict = Just sampleVerdict
    , discuss = Nothing
    , startAs = Just "shop"
    , workspace = "~/workspace"
    , standOut = List.take 1 sampleStandOut
    , builtAsOne = [ { id = "sh-30", title = "Open the till", workingMinutes = 962, tokens = 330000000 } ]
    , othersWorse = [ "site" ]
    , standOutFactor = 2
    , behind =
        Just
            { last = { features = 4, bugs = 3, tasks = 23 }
            , before = { features = 40, bugs = 20, tasks = 30 }
            , epic = Just { id = "sh-20", title = "Rename the shelves", stories = 21 }
            , rose = [ { role = "reviewer-spec", was = 1400000, mean = 8000000 } ]
            }
    , day = Just { date = "2026-03-03", relative = "yesterday", partial = False, before = Just "2026-03-02", after = Just "now" }
    , days = [ "2026-03-01", "2026-03-02", "2026-03-03" ]
    , metrics =
        [ metric "Working time" "minutes" 12 35 80
        , metric "Agents' tokens" "tokens" 2000000 8000000 21000000
        , metric "Main session's tokens" "tokens" 900000 3000000 9000000
        , metric "Delivery time" "minutes" 20 60 700
        ]
    , stories =
        [ story "sh-1" "Show the cart" "2026-03-01" "09:30" [ Just 12, Just 2000000, Just 900000, Just 20 ]
        , story "sh-2" "Fix the totals" "2026-03-01" "16:10" [ Just 80, Just 21000000, Just 9000000, Just 700 ]
        , story "sh-3" "Keep a cart a day" "2026-03-03" "11:00" [ Just 35, Just 8000000, Nothing, Just 60 ]
        , story "sh-4" "Name each shelf" "2026-03-03" "20:45" [ Just 20, Just 4000000, Just 2000000, Nothing ]
        ]
    }


{-| A made-up verdict with a line of each mark, the kinds of one metric and a
metric that not all stories have.
-}
sampleVerdict : Trends.Verdict
sampleVerdict =
    { heading = "Got worse"
    , stories = 130
    , needed = 30
    , full = 120
    , last = 30
    , before = 90
    , lines =
        [ sampleMetricLine "Working time" "minutes" 130 32 20 "better"
        , { name = "Agents' tokens"
          , unit = "tokens"
          , have = 130
          , compared =
                Just
                    { typical = 16900000
                    , was = 9300000
                    , change = Just 81.7
                    , mark = "worse"
                    , kinds =
                        [ { name = "new input", typical = 1200000, was = 723000, worse = True }
                        , { name = "read from it", typical = 15500000, was = 8300000, worse = True }
                        , { name = "output", typical = 90000, was = 81000, worse = False }
                        ]
                    }
          }
        , sampleMetricLine "Main session's tokens" "tokens" 116 6500000 8800000 ""
        , sampleMetricLine "Delivery time" "minutes" 130 32 46 "not judged"
        ]
    }


sampleFewStories : Trends.Verdict
sampleFewStories =
    { heading = "All systems nominal"
    , stories = 97
    , needed = 30
    , full = 120
    , last = 24
    , before = 72
    , lines =
        [ sampleMetricLine "Working time" "minutes" 97 18 22 ""
        , { name = "Main session's tokens", unit = "tokens", have = 2, compared = Nothing }
        ]
    }


sampleTooEarly : Trends.Verdict
sampleTooEarly =
    { heading = "Too early to tell"
    , stories = 29
    , needed = 30
    , full = 120
    , last = 0
    , before = 0
    , lines = [ { name = "Working time", unit = "minutes", have = 29, compared = Nothing } ]
    }


sampleMetricLine : String -> String -> Int -> Float -> Float -> String -> Trends.Line
sampleMetricLine name unit have was typical mark =
    { name = name
    , unit = unit
    , have = have
    , compared = Just { typical = typical, was = was, change = Just ((typical - was) / was * 100), mark = mark, kinds = [] }
    }


sampleFeed : msg -> Html msg
sampleFeed noop =
    FeedSection.feed
        [ ( "a", sampleFeedEntry noop "The cart is ready" "Totals are shown, see dk-12." Nothing )
        , ( "b", sampleFeedEntry noop "The fonts are fixed" "Every heading uses one size." (Just "docket is stopping") )
        ]


sampleFeedEntry : msg -> String -> String -> Maybe String -> Html msg
sampleFeedEntry noop title words refused =
    let
        links : RichView.Links RichView.LinkEvent
        links =
            RichView.eventLinks [ "dk" ] "/work/shop"
    in
    Html.map (\_ -> noop)
        (FeedSection.feedEntry
            { links = { links | linkFiles = False }
            , title = title
            , titleDoc = RichText.fromText title
            , session = "Shop dispatch"
            , project = "shop"
            , time = "15:34"
            , doc = RichText.fromText words
            , refused = refused
            }
        )


flowing : Html msg -> Html msg
flowing piece =
    div [ class "guide-flow" ] [ piece ]


sampleReportBox : msg -> String -> List String -> Html msg -> Html msg
sampleReportBox noop text_ files unsent =
    Reporter.reportBox
        { text = text_
        , files = files
        , unsent = unsent
        , onType = \_ -> noop
        , onFiles = \_ -> noop
        , onDragOver = noop
        , onSubmit = noop
        , onCancel = noop
        , shift = Nothing
        }


sampleUnsent : msg -> Html msg
sampleUnsent noop =
    Reporter.unsentReports
        [ { name = "The Send button is hidden", state = "Waiting for a connection", actions = Nothing }
        , { name = "screen.png", state = "Not filed: attachments over 32 MiB", actions = Just { boxHolds = False, onPutBack = noop, onDiscard = noop } }
        ]


sampleRefusedReport : msg -> Html msg
sampleRefusedReport noop =
    Reporter.unsentReports
        [ { name = "The count is off", state = "Not filed: docket is stopping", actions = Just { boxHolds = True, onPutBack = noop, onDiscard = noop } } ]


sampleReportList : msg -> Html msg
sampleReportList noop =
    let
        links : RichView.Links msg
        links =
            sampleLinks noop
    in
    Reporter.reportList
        { unhandled =
            [ { id = "r4", at = Just "15:34", text = "The Send button is hidden", files = [], bead = Nothing }
            , { id = "r3", at = Just "14:30", text = "", files = [ "screen.png", "server.log" ], bead = Nothing }
            , { id = "r2", at = Just "10:42", text = "", files = [], bead = Nothing }
            ]
        , inBead =
            [ { id = "r1", at = Just "09:15", text = "The total is missing", files = [], bead = Just { id = "dk-12", title = "Show the cart total", status = "open" } } ]
        , links = { links | prefixes = [ "dk" ] }
        , onClose = noop
        }


captioned : String -> Html msg -> Html msg
captioned name piece =
    figure [ attribute "data-sample" name ] [ piece, figcaption [] [ text name ] ]


{-| The first card of a stack, open, with the owner elsewhere. A sample sets
what differs.
-}
sampleCardConfig : msg -> CardView.CardConfig msg
sampleCardConfig noop =
    { position = 1
    , card = sampleCard
    , answer = Open
    , place = NoPlace
    , details = \_ -> False
    , optionDetails = Nothing
    , onPick = \_ -> noop
    , onPark = noop
    , onType = \_ -> noop
    , onUse = noop
    , onEnter = noop
    , onButtonDown = noop
    , onToggle = \_ _ -> noop
    , onFocus = noop
    , onTypedAnswer = noop
    , onFieldFocus = noop
    , onFieldBlur = noop
    , shift = Nothing
    , optionKeys = [ "a", "b", "c", "d" ]
    , typed = ""
    , links = sampleLinks noop
    , onPress = Decode.fail "no press is heard"
    , earlier = { content = CardView.EarlierShort, onPress = noop }
    , above = ""
    }


viewSwatch : String -> Html msg
viewSwatch name =
    div [ class "swatch-row" ]
        [ span
            [ class "swatch"
            , attribute "data-swatch" name
            , style "background-color" ("var(" ++ name ++ ")")
            ]
            []
        , span [ attribute "data-part" "palette-name" ] [ text name ]
        ]


palette : List String
palette =
    [ "--board-ground"
    , "--card-ground"
    , "--ink"
    , "--ink-muted"
    , "--rule"
    , "--focused-ground"
    , "--focused-ink"
    , "--focused-muted"
    , "--focused-line"
    , "--typing-card-line"
    , "--typing-field-line"
    , "--field-ground"
    , "--picked-ground"
    , "--picked-ink"
    , "--answered-label"
    , "--parked-ink"
    , "--active-bar"
    , "--inactive-bar"
    , "--send-ground"
    , "--send-ink"
    , "--disabled-ink"
    , "--error-ink"
    , "--trend-mark"
    , "--trend-out"
    , "--code-ground"
    , "--code-marked"
    , "--code-ink"
    , "--code-keyword"
    , "--code-string"
    , "--code-comment"
    , "--code-number"
    , "--code-function"
    , "--code-type"
    , "--code-builtin"
    , "--code-constant"
    , "--code-operator"
    ]


sampleWorkTree : msg -> Html msg
sampleWorkTree noop =
    let
        shopUnits : List Snapshot.Unit
        shopUnits =
            [ sampleUnit "done" "" "" False
            , sampleUnit "blocked" "human" "" False
            , sampleUnit "blocked" "" "14:30" False
            , sampleUnit "blocked" "" "" False
            , sampleUnit "working" "" "" False
            , sampleUnit "landed" "" "" False
            , sampleUnit "working" "" "" True
            , sampleUnit "paused" "" "" False
            , sampleUnit "working" "" "" False
            ]
    in
    div [ class "guide-work" ]
        [ WorkSection.workProject
            { name = "shop"
            , units = shopUnits
            , folded = False
            , waiting = 2
            , inTerminal = True
            , idle = True
            , onToggle = noop
            , sessions =
                List.indexedMap (\index session -> ( String.fromInt index, session ))
                    [ WorkSection.renamableWorkSession []
                        { name = "Shop dispatch", onRename = Just noop, box = Nothing, unsent = False, refused = Nothing }
                        { label = "Shop dispatch"
                        , status = "busy"
                        , marked = False
                        , about = []
                        , withoutDocket = False
                        , waiting = 2
                        , onMessage = Just noop
                        , messages = []
                        , box = Nothing
                        , units =
                            [ sampleLine noop True (sampleUnit "done" "" "" False)
                            , sampleLine noop False (withId "dk-13" (sampleUnit "blocked" "human" "" False))
                            , sampleLine noop False (withId "dk-14" (sampleUnit "blocked" "" "14:30" False))
                            , sampleLine noop False (withId "dk-15" (sampleUnit "blocked" "" "" False))
                            , sampleLine noop False (withId "dk-16" (withProgress (sampleUnit "working" "" "" False)))
                            , sampleLine noop False (withId "dk-17" (sampleUnit "landed" "" "" False))
                            , sampleLine noop False (withId "dk-18" (sampleUnit "working" "" "" True))
                            , sampleLine noop False (withId "dk-19" (sampleUnit "paused" "" "" False))
                            ]
                        , note = Nothing
                        }
                    , WorkSection.renamableWorkSession []
                        { name = "Fix fonts"
                        , onRename = Just noop
                        , box = Just { text = "Fix the fonts", onType = \_ -> noop, onSave = noop, onCancel = noop, shift = Nothing }
                        , unsent = False
                        , refused = Nothing
                        }
                        { label = "Fix fonts"
                        , status = "waiting: permission prompt"
                        , marked = True
                        , about = []
                        , withoutDocket = True
                        , waiting = 0
                        , units = []
                        , onMessage = Nothing
                        , messages = sampleMessages noop
                        , box = Just (sampleMessageBox noop)
                        , note = Nothing
                        }
                    , WorkSection.renamableWorkSession []
                        { name = "Fix footer", onRename = Just noop, box = Nothing, unsent = False, refused = Just { why = "unknown session s1", typed = "Footer links" } }
                        { label = "Fix footer"
                        , status = "idle since 10:42"
                        , marked = True
                        , about = sampleIdle noop "Fix footer"
                        , withoutDocket = False
                        , waiting = 0
                        , units = [ sampleLine noop False (withId "dk-20" (sampleUnit "working" "" "" False)) ]
                        , onMessage = Just noop
                        , messages = []
                        , box = Nothing
                        , note = Nothing
                        }
                    , WorkSection.workSession
                        { label = "Fix header"
                        , status = "idle"
                        , marked = False
                        , about =
                            Removing.viewClose { onClose = Just noop, unsent = False, refused = Nothing }
                                ++ [ ( "remove", sampleRemove noop "Fix header" ) ]
                        , withoutDocket = False
                        , waiting = 0
                        , units = []
                        , onMessage = Just noop
                        , messages = []
                        , box = Nothing
                        , note = Just "landed"
                        }
                    , WorkSection.workSession
                        { label = "no session"
                        , status = ""
                        , marked = False
                        , about = []
                        , withoutDocket = False
                        , waiting = 0
                        , units = []
                        , onMessage = Nothing
                        , messages = []
                        , box = Nothing
                        , note = Nothing
                        }
                    ]
            }
        , WorkSection.workProject
            { name = "blog"
            , units = [ withId "dk-21" (sampleUnit "working" "" "" False), withId "dk-22" (sampleUnit "done" "" "" False) ]
            , folded = True
            , waiting = 3
            , inTerminal = False
            , idle = False
            , onToggle = noop
            , sessions = []
            }
        , WorkSection.workProject
            { name = "infra"
            , units = [ withId "dk-31" (sampleUnit "blocked" "human" "" False) ]
            , folded = True
            , waiting = 0
            , inTerminal = False
            , idle = False
            , onToggle = noop
            , sessions = []
            }
        ]


{-| One session's line for each state the tree does not show, and what the
section shows with none.
-}
workSamples : msg -> List (Html msg)
workSamples noop =
    let
        base : WorkSection.WorkSessionConfig msg
        base =
            { label = "Fix fonts"
            , status = "idle"
            , marked = False
            , about = []
            , withoutDocket = False
            , waiting = 0
            , units = []
            , onMessage = Just noop
            , messages = []
            , box = Nothing
            , note = Nothing
            }

        naming : Rename.Naming msg
        naming =
            { name = base.label, onRename = Just noop, box = Nothing, unsent = False, refused = Nothing }

        line : WorkSection.WorkSessionConfig msg -> Html msg
        line =
            WorkSection.renamableWorkSession [] naming

        under : List ( String, Html msg ) -> Html msg
        under about =
            line { base | about = about }

        lastMessages : Bool -> Html msg
        lastMessages open =
            line
                { base
                    | status = "idle since 10:42"
                    , marked = True
                    , about = [ ( "messages", sampleLastMessages noop open ) ]
                }
    in
    [ captioned "name not sent yet"
        (WorkSection.renamableWorkSession [] { naming | unsent = True } base)
    , captioned "name too long"
        (WorkSection.renamableWorkSession []
            { naming | box = Just { text = String.repeat 101 "x", onType = \_ -> noop, onSave = noop, onCancel = noop, shift = Nothing } }
            base
        )
    , captioned "stalled"
        (WorkSection.flaggedWorkSession [] "stalled: idle since 10:42 after a nudge" naming { base | status = "busy" })
    , captioned "last messages, folded" (lastMessages False)
    , captioned "last messages, open" (lastMessages True)
    , captioned "close not sent yet"
        (under (Removing.viewClose { onClose = Nothing, unsent = True, refused = Nothing }))
    , captioned "close refused"
        (under (Removing.viewClose { onClose = Just noop, unsent = False, refused = Just "docket is stopping" }))
    , captioned "removed line"
        (WorkSection.renamableWorkSession []
            { naming | onRename = Nothing }
            { base | onMessage = Nothing, about = [ ( "removed", Removing.removedLine { name = base.label, unsent = False, refused = Nothing } ) ] }
        )
    , captioned "remove asked in Work"
        (under [ ( "remove", Removing.viewRemove base.label { asking = True, onRemove = noop, onYes = noop, onNo = noop } ) ])
    , captioned "dismiss refused"
        (WorkSection.renamableWorkSession []
            { naming | onRename = Nothing }
            { base
                | status = ""
                , onMessage = Nothing
                , messages =
                    [ WorkSection.sessionMessage
                        { text = "Continue with the tests"
                        , state = Just "not picked up, the session has ended"
                        , unsent = False
                        , refused = Just "docket is stopping"
                        , onDismiss = Just noop
                        }
                    ]
            }
        )
    , captioned "no agents" WorkSection.noAgents
    , captioned "scheduler runs" (SchedulerRuns.view Connection.initial sampleRuns)
    ]


{-| What a pass found, with beads under some of its counts, a project that
cannot be read and a refused start.
-}
sampleHeld : Snapshot.Counts
sampleHeld =
    { waiting = 14
    , startedBefore = 2
    , workedOn = 1
    , onHold = 0
    , inUnmarkedEpic = 0
    , noMarkedSubEpic = 0
    , storyBesideSubEpics = 0
    , emptyEpic = 0
    , startable = 1
    , unreadable = [ "shop" ]
    , refused = Just { id = "al-g", why = "no space left" }
    }


{-| A run in each standing, and one with each flag.
-}
sampleRuns : List Snapshot.Run
sampleRuns =
    let
        run : String -> String -> String -> Maybe Snapshot.RunFlag -> Snapshot.Run
        run epic title standing flag =
            { epic = epic, title = title, startedAt = Just (Time.millisToPosix 1798189200000), standing = standing, flag = flag }

        flaggedAt : Time.Posix
        flaggedAt =
            Time.millisToPosix 1798194000000
    in
    [ run "sh-17" "Search" "starting" Nothing
    , run "sh-14" "Gift cards" "writing stories" Nothing
    , run "sh-16" "Fonts" "working" Nothing
    , run "sh-15" "Checkout" "blocked" Nothing
    , run "sh-13" "Phone app" "ready to land" Nothing
    , run "sh-12" "Cart" "landed" Nothing
    , run "sh-8" "Reviews" "stories written" Nothing
    , run "sh-11" "Invoices" "ended" (Just (Snapshot.Ended "tab gone"))
    , run "sh-10" "Prices" "working" (Just (Snapshot.IdleAfterNudge flaggedAt))
    , run "sh-9" "Stock" "working" (Just (Snapshot.StoppedAfterResume flaggedAt))
    ]


sampleLastMessages : msg -> Bool -> Html msg
sampleLastMessages noop open =
    LastMessages.workIdle (sampleLinks noop)
        { lastPrompt = Just "Make the headings smaller\nAnd the footer links too."
        , promptOpen = open
        , onTogglePrompt = \_ -> noop
        , response = [ Paragraph [ Text "The headings are 20 px now." ], Paragraph [ Text "The footer links are next." ] ]
        , responseOpen = open
        , onToggleResponse = \_ -> noop
        }


{-| What stands under an idle session's line, with both its messages.
-}
sampleIdle : msg -> String -> List ( String, Html msg )
sampleIdle noop name =
    [ ( "messages"
      , LastMessages.workIdle
            { prefixes = []
            , onBead = \_ -> noop
            , onBeadHover = \_ _ -> noop
            , onBeadLeave = noop
            , project = "shop"
            , onFile = \_ _ -> noop
            , linkFiles = True
            }
            { lastPrompt = Just "Make the headings smaller"
            , promptOpen = False
            , onTogglePrompt = \_ -> noop
            , response = RichText.fromText "Done: the headings are 20 px now."
            , responseOpen = False
            , onToggleResponse = \_ -> noop
            }
      )
    , ( "remove", sampleRemove noop name )
    ]


sampleRemove : msg -> String -> Html msg
sampleRemove noop name =
    Removing.viewRemove name { asking = False, onRemove = noop, onYes = noop, onNo = noop }


{-| A message in each of its states.
-}
sampleMessages : msg -> List (Html msg)
sampleMessages noop =
    let
        waiting : { text : String, state : Maybe String, unsent : Bool, refused : Maybe String, onDismiss : Maybe msg }
        waiting =
            { text = "Continue with the tests", state = Just "not picked up yet", unsent = False, refused = Nothing, onDismiss = Nothing }
    in
    List.map WorkSection.sessionMessage
        [ waiting
        , { waiting | state = Just "not picked up, the session has ended", onDismiss = Just noop }
        , { waiting | state = Just "not picked up, the session was replaced", onDismiss = Just noop }
        , { waiting | state = Nothing, unsent = True }
        , { waiting | state = Nothing, refused = Just "unknown session s1", onDismiss = Just noop }
        ]


sampleMessageBox : msg -> Html msg
sampleMessageBox noop =
    WorkSection.messageBox
        { key = "guide"
        , label = "Fix fonts"
        , text = "Skip the docs"
        , onType = \_ -> noop
        , onSend = noop
        , onCancel = noop
        , shift = Nothing
        }


sampleLine : msg -> Bool -> Snapshot.Unit -> Html msg
sampleLine noop open given =
    WorkSection.unit
        { open = open
        , onToggle = noop
        , prefixes = []
        , onBead = \_ -> noop
        , onBeadHover = \_ _ -> noop
        , onBeadLeave = noop
        , connection = Connection.replyTimed (Time.millisToPosix 1798279800000) Connection.initial
        }
        given


withProgress : Snapshot.Unit -> Snapshot.Unit
withProgress given =
    { given
        | progress =
            Just
                { stories = 4
                , storiesDone = 1
                , lastStep = "dk-9.2"
                , started = Time.millisToPosix 1798268400000
                , timedTo = Time.millisToPosix 1798279200000
                , worked = 7200
                , waited = 1500
                , storyTimes = [ 3600 ]
                }
    }


withId : String -> Snapshot.Unit -> Snapshot.Unit
withId id given =
    { given | unit = id }


{-| One of each kind of text and block a card's longer texts can hold.
-}
renderedSample : RichText.Doc
renderedSample =
    [ Heading 1 [ Text "Plan" ]
    , Paragraph
        [ Text "Read "
        , Code "go.mod"
        , Text ", then "
        , Emphasis [ Text "run" ]
        , Text " it, "
        , Strong [ Text "twice" ]
        , Text ", and drop "
        , Strike [ Text "the cache" ]
        , Text ". See "
        , Text "dk-5lb.59"
        , Text " and "
        , Link Web "https://example.com/spec" [ Text "the spec" ]
        , Text ", or "
        , Link Path "docs/spec.md" [ Text "docs/spec.md" ]
        , Text "."
        , Break
        , Text "<b>raw html</b> stays as written, and an image shows only its alt text: logo"
        ]
    , ListBlock { ordered = False, start = 0, items = [ plainItem "read the file", plainItem "run the tests" ] }
    , ListBlock { ordered = True, start = 1, items = [ plainItem "first", plainItem "second" ] }
    , ListBlock
        { ordered = False
        , start = 0
        , items =
            [ { task = Just True, blocks = [ Paragraph [ Text "done" ] ] }
            , { task = Just False, blocks = [ Paragraph [ Text "to do" ] ] }
            ]
        }
    , Table
        { align = [ AlignLeft, AlignRight ]
        , head = [ [ Text "port" ], [ Text "use" ] ]
        , rows = [ [ [ Text "8080" ], [ Text "default" ] ], [ [ Text "9090" ], [ Text "spare" ] ] ]
        }
    , Quote [ Paragraph [ Text "Every machine has it free." ] ]
    , CodeBlock
        { language = "go"
        , tokens =
            [ { class = "kd", text = "func" }
            , { class = "", text = " " }
            , { class = "nx", text = "main" }
            , { class = "p", text = "()" }
            , { class = "", text = " " }
            , { class = "p", text = "{}" }
            ]
        }
    , CodeBlock { language = "", tokens = [ { class = "", text = "plain text, no language" } ] }
    ]


plainItem : String -> RichText.Item
plainItem words =
    { task = Nothing, blocks = [ Paragraph [ Text words ] ] }

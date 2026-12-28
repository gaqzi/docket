module Reports.Reporter exposing
    ( Context
    , Msg(..)
    , ReportLine
    , Reporter
    , State
    , closeList
    , closeReporter
    , decoder
    , encodeReports
    , initial
    , reportBox
    , reportBoxKey
    , reportButton
    , reportList
    , reportStep
    , reportStoreAtStart
    , reportStoredMsg
    , reportsButton
    , restored
    , secondGone
    , unsentReports
    , update
    , viewReportBox
    , viewReportList
    , viewUnsent
    )

{-| The reporter: the report box, the list of reports and the reports waiting to
be sent. Their state, what their messages do to it, how it is saved and how they
are drawn. It stores and sends nothing itself: both are returned as effects.
-}

import Browser.Dom as Dom
import Connection.Connection as Connection
import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Html exposing (Html, button, div, h2, input, label, p, span, text, textarea)
import Html.Attributes exposing (attribute, class, disabled, id, multiple, type_, value)
import Html.Events exposing (on, onClick, onInput, preventDefaultOn)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (ShiftKey, keycapOf, onPlainEnter)
import Kit.Flags exposing (Flags, startsFromStorage)
import Kit.Keys as Keys
import Kit.ReportStep as ReportStep
import Kit.RichView exposing (Anchor, Links, textLinks)
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot as Snapshot exposing (Snapshot)
import State.Snapshot.Backlog exposing (Backlog)
import Task


{-| The open report box, the queue of the reports filed and not yet confirmed,
and whether the list of reports is open.
-}
type alias State =
    { reporter : Maybe Reporter
    , reports : UnsentReports.Queue
    , reportList : Bool
    }


initial : State
initial =
    { reporter = Nothing, reports = UnsentReports.empty, reportList = False }


{-| The open report box and what is in it.
-}
type alias Reporter =
    { text : String
    , files : List UnsentReports.Attachment
    }


type Msg
    = ReportOpened
    | ReportClosed
    | ReportTyped String
    | ReportFilesPicked (List UnsentReports.Attachment)
    | ReportSubmitted
    | ReportScrolled { x : Float, y : Float }
    | ReportReplied String UnsentReports.Reply
    | ReportsListed (List UnsentReports.Stored)
    | ReportRead String UnsentReports.Record
    | ReportPutBack String
    | ReportDiscarded String
    | ReportListToggled
    | ReportListClosed
    | ReportDraggedOver


{-| What the reporter reads and does not own: the id of the page, and the page
as a report filed at this scroll holds it, whole and with its cards named by
reference. The state is the one filed with it.
-}
type alias Context =
    { page : String
    , savedPage : { x : Float, y : Float } -> State -> { page : String, refPage : String }
    }


{-| Filing, Put back or Discard on a page restored from a report first drops the
saved reports.
-}
update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    let
        live : () -> State
        live () =
            { state | reports = UnsentReports.discardRestored state.reports }
    in
    case msg of
        ReportOpened ->
            ( { state | reporter = Just (Maybe.withDefault emptyReporter state.reporter) }
            , [ Say Nothing, focusReportText ]
            )

        ReportClosed ->
            ( closeReporter state, [] )

        ReportTyped typed ->
            ( withReporter (\r -> { r | text = typed }) state, [] )

        ReportFilesPicked files ->
            ( withReporter (\r -> { r | files = files }) state, [] )

        ReportSubmitted ->
            if hasReport state then
                ( state
                , [ Run (Task.perform (\v -> ReportScrolled { x = v.viewport.x, y = v.viewport.y }) Dom.getViewport) ]
                )

            else
                ( state, [] )

        ReportScrolled scroll ->
            case state.reporter of
                Just reporter ->
                    if hasReport state then
                        fileReport context scroll reporter (live ())

                    else
                        ( state, [] )

                Nothing ->
                    ( state, [] )

        ReportReplied id reply ->
            let
                ( reports, store ) =
                    UnsentReports.reply id reply state.reports

                said : List (Effect Msg)
                said =
                    case reply of
                        UnsentReports.Filed filed ->
                            [ Say (Just ("Filed " ++ filed)) ]

                        _ ->
                            []
            in
            ( { state | reports = reports }, said ++ storing store )

        ReportsListed stored ->
            queued state (UnsentReports.listed stored state.reports)

        ReportRead id record ->
            readReport context id record state

        ReportPutBack id ->
            if boxHolds state then
                ( live (), [] )

            else
                ( live (), storing (UnsentReports.putBack id (live ()).reports) )

        ReportDiscarded id ->
            queued state (UnsentReports.discard id (live ()).reports)

        ReportListToggled ->
            ( { state | reportList = not state.reportList }, [] )

        ReportListClosed ->
            ( closeList state, [] )

        ReportDraggedOver ->
            ( state, [] )


{-| What a second gone by does to the queue of reports.
-}
secondGone : State -> ( State, List (Effect Msg) )
secondGone state =
    queued state (UnsentReports.tick state.reports)


queued : State -> ( UnsentReports.Queue, List Encode.Value ) -> ( State, List (Effect Msg) )
queued state ( reports, store ) =
    ( { state | reports = reports }, storing store )


storing : List Encode.Value -> List (Effect Msg)
storing operations =
    if List.isEmpty operations then
        []

    else
        [ StoreReports operations ]


{-| Queues what the box holds, with the page as it is, and empties the box.
-}
fileReport : Context -> { x : Float, y : Float } -> Reporter -> State -> ( State, List (Effect Msg) )
fileReport context scroll reporter state =
    let
        savedPage : { page : String, refPage : String }
        savedPage =
            context.savedPage scroll state

        ( reports, store ) =
            UnsentReports.file context.page
                { text = reporter.text
                , files = reporter.files
                , page = savedPage.page
                , refPage = savedPage.refPage
                }
                state.reports
    in
    ( { state | reports = reports, reporter = Just emptyReporter }
    , storing store ++ [ focusReportText ]
    )


readReport : Context -> String -> UnsentReports.Record -> State -> ( State, List (Effect Msg) )
readReport context id record state =
    let
        ( reports, store, result ) =
            UnsentReports.read id record (not (boxHolds state)) state.reports

        read : State
        read =
            { state | reports = reports }
    in
    case result of
        UnsentReports.Upload report ->
            ( read
            , storing store
                ++ [ Upload
                        { id = id
                        , request = Requests.reportUpload context.page id { text = report.text, page = report.page, files = List.map .name report.files }
                        , files = report.files
                        }
                        (ReportReplied id)
                   ]
            )

        UnsentReports.PutBack report ->
            ( { read | reporter = Just report }, storing store ++ [ focusReportText ] )

        UnsentReports.Unused ->
            ( read, storing store )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        ReportOpened ->
            ReportStep.Listed "ReportOpened"

        ReportClosed ->
            ReportStep.Listed "ReportClosed"

        ReportTyped _ ->
            ReportStep.Typing "ReportTyped"

        ReportFilesPicked _ ->
            ReportStep.Listed "ReportFilesPicked"

        ReportSubmitted ->
            ReportStep.Listed "ReportSubmitted"

        ReportScrolled _ ->
            ReportStep.Listed "ReportScrolled"

        ReportReplied _ _ ->
            ReportStep.Listed "ReportReplied"

        ReportsListed _ ->
            ReportStep.Listed "ReportsListed"

        ReportRead _ _ ->
            ReportStep.Listed "ReportRead"

        ReportPutBack _ ->
            ReportStep.Listed "ReportPutBack"

        ReportDiscarded _ ->
            ReportStep.Listed "ReportDiscarded"

        ReportListToggled ->
            ReportStep.Listed "ReportListToggled"

        ReportListClosed ->
            ReportStep.Listed "ReportListClosed"

        ReportDraggedOver ->
            ReportStep.Unlisted "ReportDraggedOver"


{-| What Shift is remembered under for the report box, which has no card: an
answer field goes by its card's id, and no card has this one.
-}
reportBoxKey : String
reportBoxKey =
    "report"


reportTextId : String
reportTextId =
    "report-text"


focusReportText : Effect msg
focusReportText =
    Do (Task.attempt (\_ -> ()) (Dom.focus reportTextId))


{-| Whether the box holds text or files, which a report put back would replace.
-}
boxHolds : State -> Bool
boxHolds state =
    case state.reporter of
        Just reporter ->
            reporter.text /= "" || not (List.isEmpty reporter.files)

        Nothing ->
            False


{-| Whether the open box holds text or a file worth filing.
-}
hasReport : State -> Bool
hasReport state =
    case state.reporter of
        Just reporter ->
            String.trim reporter.text /= "" || not (List.isEmpty reporter.files)

        Nothing ->
            False


closeReporter : State -> State
closeReporter state =
    { state | reporter = Nothing }


closeList : State -> State
closeList state =
    { state | reportList = False }


emptyReporter : Reporter
emptyReporter =
    { text = "", files = [] }


withReporter : (Reporter -> Reporter) -> State -> State
withReporter change state =
    { state | reporter = Maybe.map change state.reporter }


{-| The state a report saved, on the live page: the box closed and the queue
paused.
-}
restored : State -> State -> State
restored live saved =
    closeReporter { saved | reports = UnsentReports.restored live.reports saved.reports }


{-| Whether the list is open, and the unsent reports; nothing of those when there
never was one, as a page saved before them.
-}
encodeReports : State -> List ( String, Encode.Value )
encodeReports state =
    ( "reportList", Encode.bool state.reportList )
        :: (UnsentReports.encode state.reports
                |> Maybe.map (\value -> [ ( "reports", value ) ])
                |> Maybe.withDefault []
           )


{-| Reads back what encodeReports wrote, with a closed report box.
-}
decoder : Decoder State
decoder =
    Decode.map2 (\queue listOpen -> { reporter = Nothing, reports = queue, reportList = listOpen })
        (Decode.oneOf [ Decode.field "reports" UnsentReports.decoder, Decode.succeed UnsentReports.empty ])
        (Decode.oneOf [ Decode.field "reportList" Decode.bool, Decode.succeed False ])


{-| The operations on the stored reports that the page starts with: every
section's page lists them.
-}
reportStoreAtStart : Flags -> List Encode.Value
reportStoreAtStart flags =
    if startsFromStorage flags then
        [ Encode.object [ ( "list", Encode.bool True ) ] ]

    else
        []


{-| Reads what storage answers; Nothing for anything else.
-}
reportStoredMsg : Decode.Value -> Maybe Msg
reportStoredMsg answer =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.field "listed" (Decode.map ReportsListed (Decode.list UnsentReports.storedDecoder))
            , Decode.field "read"
                (Decode.map2 ReportRead
                    (Decode.field "id" Decode.string)
                    (recordDecoder
                        (Decode.field "found"
                            (Decode.map3 (\page refPage files -> { page = page, refPage = refPage, files = files })
                                (Decode.field "page" Decode.string)
                                (Decode.maybe (Decode.field "refPage" Decode.string))
                                (Decode.field "files"
                                    (Decode.list (Decode.map2 UnsentReports.Attachment (Decode.field "name" Decode.string) Decode.value))
                                )
                            )
                        )
                    )
                )
            ]
        )
        answer
        |> Result.toMaybe


{-| A read's answer, its found record read by the given decoder.
-}
recordDecoder : Decoder { page : String, refPage : Maybe String, files : List UnsentReports.Attachment } -> Decoder UnsentReports.Record
recordDecoder found =
    Decode.oneOf
        [ Decode.map UnsentReports.Found found
        , Decode.field "gone" (Decode.succeed UnsentReports.Gone)
        , Decode.field "unread" (Decode.succeed UnsentReports.Unread)
        ]


{-| The list of unsent reports while the box is closed, as the box holds it
while open; an empty node otherwise.
-}
viewUnsent : (Msg -> msg) -> State -> Html msg
viewUnsent toMsg state =
    if state.reporter == Nothing then
        unsentOf toMsg state

    else
        text ""


{-| The list of unsent reports; an empty node when there is none.
-}
unsentOf : (Msg -> msg) -> State -> Html msg
unsentOf toMsg state =
    case UnsentReports.entries state.reports of
        [] ->
            text ""

        reports ->
            unsentReports
                (List.map
                    (\report ->
                        { name = reportName report.text report.files
                        , state = reportState report.refused report.waiting
                        , actions =
                            Maybe.map
                                (\_ ->
                                    { boxHolds = boxHolds state
                                    , onPutBack = toMsg (ReportPutBack report.id)
                                    , onDiscard = toMsg (ReportDiscarded report.id)
                                    }
                                )
                                report.refused
                        }
                    )
                    reports
                )


{-| What the list calls a report: the start of its text, or of its file names.
-}
reportName : String -> List String -> String
reportName typed files =
    String.left 80
        (if String.trim typed == "" then
            String.join ", " files

         else
            typed
        )


reportState : Maybe String -> Bool -> String
reportState refused waiting =
    case refused of
        Just why ->
            "Not filed: " ++ why

        Nothing ->
            if waiting then
                "Waiting for a connection"

            else
                "Sending…"


{-| The open report box, with what is unsent; an empty node while it is closed.
-}
viewReportBox : (Msg -> msg) -> Maybe (ShiftKey msg) -> State -> Html msg
viewReportBox toMsg shift state =
    case state.reporter of
        Just reporter ->
            reportBox
                { text = reporter.text
                , files = List.map .name reporter.files
                , unsent = unsentOf toMsg state
                , onType = ReportTyped >> toMsg
                , onFiles = ReportFilesPicked >> toMsg
                , onDragOver = toMsg ReportDraggedOver
                , onSubmit = toMsg ReportSubmitted
                , onCancel = toMsg ReportClosed
                , shift = shift
                }

        Nothing ->
            text ""


{-| The list of the reports not closed, newest first by number; an empty node
while it is closed. It takes what wraps the reporter's messages and the
messages of the links in a report.
-}
viewReportList :
    { toMsg : Msg -> msg
    , onBead : String -> msg
    , onBeadHover : String -> Anchor -> msg
    , onBeadLeave : msg
    , onFile : String -> Maybe Int -> msg
    }
    -> { board : Snapshot, connection : Connection.State, backlog : Maybe Backlog }
    -> State
    -> Html msg
viewReportList config shown state =
    if state.reportList then
        let
            ( unhandled, inBead ) =
                shown.board.reports
                    |> List.sortBy (.id >> reportNumber >> negate)
                    |> List.partition (.bead >> (==) "")

            line : Snapshot.ListedReport -> ReportLine
            line =
                lineOf shown
        in
        reportList
            { unhandled = List.map line unhandled
            , inBead = List.map line inBead
            , links =
                { prefixes = shown.board.prefixes
                , onBead = config.onBead
                , onBeadHover = config.onBeadHover
                , onBeadLeave = config.onBeadLeave
                , project = ""
                , onFile = config.onFile
                , linkFiles = False
                }
            , onClose = config.toMsg ReportListClosed
            }

    else
        text ""


{-| The number of a report's id, as 62 of "r62".
-}
reportNumber : String -> Int
reportNumber id =
    Maybe.withDefault 0 (String.toInt (String.dropLeft 1 id))


lineOf : { a | connection : Connection.State, backlog : Maybe Backlog } -> Snapshot.ListedReport -> ReportLine
lineOf shown report =
    { id = report.id
    , at = report.at |> Maybe.map (Connection.timeOrDate shown.connection)
    , text = report.text
    , files = report.files
    , bead =
        if report.bead == "" then
            Nothing

        else
            Just (reportedBead shown.backlog report.bead)
    }


{-| What the backlog says of a report's bead: its title and state, or why there
is none.
-}
reportedBead : Maybe Backlog -> String -> { id : String, title : String, status : String }
reportedBead answered id =
    answered
        |> Maybe.map .reportBeads
        |> Maybe.withDefault []
        |> List.filter (.id >> (==) id)
        |> List.head
        |> Maybe.map
            (\bead ->
                { id = id
                , title = bead.title
                , status =
                    if bead.error == "" then
                        String.replace "_" " " bead.status

                    else
                        bead.error
                }
            )
        |> Maybe.withDefault { id = id, title = "", status = "" }


{-| The button that opens the report box.
-}
reportButton : { onOpen : msg } -> Html msg
reportButton config =
    button
        [ id "report-button"
        , class "report-button"
        , attribute "data-piece" "report-button"
        , attribute "data-state" "default"
        , onClick config.onOpen
        ]
        (text "Report" :: keycapOf Keys.OpenReport)


{-| The button that opens and closes the list of reports, counting those not
handled yet.
-}
reportsButton : { unhandled : Int, onPress : msg } -> Html msg
reportsButton config =
    button
        [ class "reports-button"
        , attribute "data-piece" "reports-button"
        , attribute "data-state" "default"
        , onClick config.onPress
        ]
        [ text
            (if config.unhandled == 0 then
                "Reports"

             else
                "Reports (" ++ String.fromInt config.unhandled ++ ")"
            )
        ]


{-| A report as its line in the list shows it. at is the time as shown, and
status is the bead's state or why there is none; "" is a field not known.
-}
type alias ReportLine =
    { id : String
    , at : Maybe String
    , text : String
    , files : List String
    , bead : Maybe { id : String, title : String, status : String }
    }


{-| The list of the reports not closed: those not handled yet above those in a
bead.
-}
reportList : { unhandled : List ReportLine, inBead : List ReportLine, links : Links msg, onClose : msg } -> Html msg
reportList config =
    let
        group : String -> String -> List ReportLine -> List (Html msg)
        group state heading lines =
            if List.isEmpty lines then
                []

            else
                [ div [ attribute "data-part" "group", attribute "data-state" state ]
                    (h2 [ attribute "data-part" "heading" ] [ text (heading ++ " (" ++ String.fromInt (List.length lines) ++ ")") ]
                        :: List.map (viewLine config.links) lines
                    )
                ]

        groups : List (Html msg)
        groups =
            group "unhandled" "Not handled yet" config.unhandled
                ++ group "in-bead" "In a bead" config.inBead
    in
    div
        [ class "report-list"
        , attribute "data-piece" "reports-list"
        , attribute "data-state" "default"
        ]
        (button [ attribute "data-part" "close", onClick config.onClose ] [ text "Close" ]
            :: (if List.isEmpty groups then
                    [ p [] [ text "No open reports" ] ]

                else
                    groups
               )
        )


viewLine : Links msg -> ReportLine -> Html msg
viewLine links line =
    let
        part : String -> List (Html msg) -> Html msg
        part name =
            span [ attribute "data-part" name ]

        known : String -> String -> Maybe (Html msg)
        known name words =
            if words == "" then
                Nothing

            else
                Just (part name [ text words ])

        said : Html msg
        said =
            if line.text /= "" then
                div [ attribute "data-part" "text" ] [ text line.text ]

            else if not (List.isEmpty line.files) then
                div [ attribute "data-part" "files" ] [ text (String.join ", " line.files) ]

            else
                div [ attribute "data-part" "lost" ] [ text "its text is no longer in docket's log files" ]

        beadParts : List (Html msg)
        beadParts =
            case line.bead of
                Just bead ->
                    [ div []
                        (List.filterMap identity
                            [ Just (part "bead" (textLinks links bead.id))
                            , known "title" bead.title
                            , known "status" bead.status
                            ]
                        )
                    ]

                Nothing ->
                    []
    in
    div [ attribute "data-part" "report" ]
        (div []
            (List.filterMap identity
                [ Just (part "id" [ text line.id ])
                , Maybe.map (\at -> part "at" [ text at ]) line.at
                ]
            )
            :: said
            :: beadParts
        )


{-| The report box: a text area, a drop area over a file input with the chosen
file names, File, Cancel and what is unsent. Enter submits, as onPlainEnter has it.
-}
reportBox :
    { text : String
    , files : List String
    , unsent : Html msg
    , onType : String -> msg
    , onFiles : List UnsentReports.Attachment -> msg
    , onDragOver : msg
    , onSubmit : msg
    , onCancel : msg
    , shift : Maybe (ShiftKey msg)
    }
    -> Html msg
reportBox config =
    div
        [ id "report-box"
        , class "report-box"
        , attribute "data-piece" "report-box"
        , attribute "data-state" (reportBoxState config.text)
        ]
        [ textarea
            ([ id "report-text"
             , attribute "data-part" "text"
             , value config.text
             , onInput config.onType
             ]
                ++ onPlainEnter config.shift config.onSubmit
            )
            []
        , label
            [ attribute "data-part" "dropzone"
            , preventDefaultOn "dragover" (Decode.succeed ( config.onDragOver, True ))
            , preventDefaultOn "drop" (Decode.map (\files -> ( config.onFiles files, True )) (Decode.at [ "dataTransfer", "files" ] (Decode.list attachmentDecoder)))
            ]
            [ input
                ([ id "report-files"
                 , attribute "data-part" "files"
                 , type_ "file"
                 , multiple True
                 , on "change" (Decode.map config.onFiles (Decode.at [ "target", "files" ] (Decode.list attachmentDecoder)))
                 ]
                    -- Emptying the input lets the same file be chosen again.
                    ++ (if List.isEmpty config.files then
                            [ value "" ]

                        else
                            []
                       )
                )
                []
            , text "Drop files here, or click to choose"
            ]
        , div [] (List.map (\name -> div [] [ text name ]) config.files)
        , button [ id "report-send", attribute "data-part" "file", onClick config.onSubmit ] [ text "File" ]
        , button [ id "report-cancel", attribute "data-part" "cancel", onClick config.onCancel ] [ text "Cancel" ]
        , config.unsent
        ]


attachmentDecoder : Decode.Decoder UnsentReports.Attachment
attachmentDecoder =
    Decode.map2 UnsentReports.Attachment (Decode.field "name" Decode.string) Decode.value


{-| The list of reports filed and not yet confirmed, oldest first; one with
actions was refused and can be put back, unless the box holds something, or
discarded.
-}
unsentReports : List { name : String, state : String, actions : Maybe { boxHolds : Bool, onPutBack : msg, onDiscard : msg } } -> Html msg
unsentReports reports =
    div
        [ class "unsent-reports"
        , attribute "data-piece" "unsent-reports"
        , attribute "data-state" "default"
        ]
        (div [ attribute "data-part" "title" ] [ text "Not sent yet" ]
            :: List.map unsentReport reports
        )


unsentReport : { name : String, state : String, actions : Maybe { boxHolds : Bool, onPutBack : msg, onDiscard : msg } } -> Html msg
unsentReport report =
    div
        (attribute "data-part" "report"
            :: (case report.actions of
                    Just _ ->
                        [ class "refused" ]

                    Nothing ->
                        []
               )
        )
        ([ div [ attribute "data-part" "text" ] [ text report.name ]
         , div [ attribute "data-part" "state" ] [ text report.state ]
         ]
            ++ (case report.actions of
                    Just actions ->
                        [ button [ attribute "data-part" "put-back", disabled actions.boxHolds, onClick actions.onPutBack ] [ text "Put back" ]
                        , button [ attribute "data-part" "discard", onClick actions.onDiscard ] [ text "Discard" ]
                        ]

                    Nothing ->
                        []
               )
        )


reportBoxState : String -> String
reportBoxState text_ =
    if text_ /= "" then
        "with text"

    else
        "empty"

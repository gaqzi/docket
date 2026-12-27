module Main exposing (Asked, BeadHover, BeadPanel, FilePanel, Flags, Held, LostThread, Model, Motion(..), Msg(..), Note, Removing, RenameBox, Report, Reporter, Scroll, answerOf, asksReplyTime, backlogInterval, boardResponse, cardKeyDecoder, cardToScroll, connectionRecordTestFor, connectionRecordTidyAtStart, connectionRecordWriteAtStart, connectionRecordWriteFor, connectionTestedMsg, cutHistory, document, encodeModel, encodeMsg, escapeIgnoredFor, fileLineScroll, inContentY, init, keyDecoder, main, messages, modelDecoder, msgDecoder, openedScrollTarget, openedSections, outsideClicksHeard, pageEventSeenMsg, placeOf, pollInterval, pressDecoder, pressesHeard, pushFor, pushReportedMsg, reportDecoder, reportResult, reportStoreAtStart, reportStoreFor, reportStoredMsg, reportUploadFor, requestsFor, restore, scrollTarget, stackToScroll, strayMoveDecoder, ticks, unsentWritesAtStart, unsentWritesFor, update, view)

import Api
import Backlog exposing (Backlog)
import Bead exposing (Bead)
import Board exposing (Board, Card, Session, Status(..))
import Browser
import Browser.Dom as Dom
import Browser.Events
import Browser.Navigation
import Bytes.Encode
import Connection
import ConnectionRecord
import Dict exposing (Dict)
import File
import Guide
import Html exposing (Html, div, text)
import Html.Attributes exposing (style)
import Html.Events
import Html.Lazy
import Http
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Keys
import Layout exposing (Layout)
import Linkify
import Outbox
import Piece
import Ports
import Priorities
import Process
import Push
import Repeats
import Set exposing (Set)
import Slots
import Start
import Sync
import Task
import Time
import Title
import WorkTree


{-| The open question about removing a session, with how it was asked.
-}
type alias Removing =
    { session : String
    , asked : Asked
    }


{-| What the session showed when the question was asked: the idle mark, else a
Work line that offers Remove for its landing, else only its stack.
-}
type Asked
    = UnderIdleMark
    | UnderLanding
    | OnStack


type alias Model =
    { page : String
    , screen : String
    , board : Board
    , backlog : Maybe Backlog
    , layout : Layout
    , groupKeys : Dict String String -- Layout.groupKeys of the layout, not saved
    , slots : List Slots.Slot -- where the page draws what it shows, not saved
    , workSlots : List Slots.Slot -- and the Work tab's projects and lines, not saved
    , messageBoxes : List WorkTree.Box -- the open message boxes
    , renameBox : Maybe RenameBox -- the open rename box
    , places : Dict String WorkTree.Place -- what was last shown of each session
    , boardTag : Maybe String
    , boardRestored : Bool
    , boardArrived : Bool -- a whole board has been read, even an empty log's at seq 0
    , typed : Dict String String
    , open : Set ( String, String )
    , openUnits : Set ( String, String )
    , foldedProjects : Set String
    , foldedBacklogProjects : Set String -- project folders, as two projects can have one name
    , backlogLabels : String -- the text of the field "Find by label"
    , optionDetails : Dict String String
    , earlier : Dict String Piece.Earlier -- the open quotes, by the card above which each is
    , focused : Maybe String
    , focusedBead : Maybe Backlog.Ref -- the backlog's focus, apart from the board's
    , choosing : Maybe Backlog.Ref -- the bead whose priority choices are open
    , ticked : List Backlog.Ref -- the backlog's selection, in the order it shows them
    , typing : Maybe String
    , pressed : Maybe (Dict String Held)
    , history : List Msg
    , restoring : Maybe String
    , notice : Maybe String
    , reporter : Maybe Reporter
    , bead : Maybe BeadPanel
    , beadTitles : Dict String String
    , beadsInFlight : Set String
    , beadsTried : Set String
    , titleAwaited : Maybe String
    , openBriefings : Set ( String, String )
    , openWaiting : Set String
    , openMessages : Set ( String, String ) -- a session and the part of its open message
    , beadHover : Maybe BeadHover
    , file : Maybe FilePanel
    , scrollPending : Bool
    , scrollAwaitsSend : Maybe String -- the session whose sent cards must leave the page before the pending scroll
    , keyList : Bool
    , reportList : Bool -- the list of reports is open
    , sync : Sync.Queue
    , reports : Outbox.Queue
    , marks : Dict String Sync.Mark
    , priorities : Priorities.Queue
    , connection : Connection.State
    , push : Maybe Push.Found -- Nothing until the shell reports web push
    , pageBuild : String
    , pageCommit : String -- of the docket that served this page, sent with its reports
    , newerPage : Bool -- the latest reply that named the page served named another than pageBuild
    , touch : Bool -- this page's device is a phone, not saved
    , shiftHeld : Set String -- the boxes Shift is held down in: card ids and reportBoxKey
    , shiftPressed : Set String -- and of those it was pressed in since their text changed
    , start : Start.State
    , removing : Maybe Removing -- the open question about removing a session
    , lost : Maybe LostThread -- the dialog open since the thread typed in went

    -- Nothing on a page that restores a report or shows the style guide.
    , connectionRecord : Maybe ConnectionRecord.Record
    }


{-| The thread that went while the owner typed in it, as the dialog shows it.
-}
type alias LostThread =
    { card : String
    , question : String
    , typed : String
    , sent : Bool -- sent from another page, not withdrawn
    , escapable : Bool -- open long enough that Esc is meant for the dialog
    }


{-| What a lane holds at a session's place: its stack, or the line of its
removal.
-}
type Entry
    = Stacked Session (List ( Card, List Card ))
    | Gone Sync.Removal


{-| How a press found a card drawn: its shape and its marks.
-}
type alias Held =
    { drawn : Piece.Drawn
    , note : Note
    }


{-| The lines a card's marks add to it.
-}
type alias Note =
    { unsent : Bool
    , sending : Bool
    , refused : Maybe String
    }


{-| The open bead panel: the id asked for and what is known of it.
-}
type alias BeadPanel =
    { id : String
    , content : Piece.BeadContent
    }


{-| The bead link the pointer is on: its id, where it sits, and why no title came.
-}
type alias BeadHover =
    { id : String
    , anchor : Piece.Anchor
    , error : Maybe String
    }


{-| The open file panel: the session and path asked for and what is known of it.
-}
type alias FilePanel =
    { session : String
    , path : String
    , content : Piece.FileContent
    , line : Maybe Int
    }


{-| The open rename box: the session, the project of its Work line, "" for its
stack, and the text.
-}
type alias RenameBox =
    { session : String
    , project : String
    , text : String
    }


{-| The open report box and what is in it.
-}
type alias Reporter =
    { text : String
    , files : List Outbox.Attachment
    }


type alias Scroll =
    { x : Float
    , y : Float
    }


type alias Report =
    { messages : List Msg
    , scroll : Scroll
    , model : Maybe Model
    }


{-| What the page's shell starts it with: unsent is what storage holds of the
changes not yet sent, and touch that the device has a touch screen and no mouse.
connection is what the connection record starts from: the loads storage kept, and
when, how and from where this one was loaded.
-}
type alias Flags =
    { page : String
    , pageBuild : String
    , pageCommit : String
    , report : Maybe String
    , view : String
    , unsent : Maybe String
    , touch : Bool
    , connection : { kept : Maybe String, at : Int, how : String, served : String }
    }


type Msg
    = Started
    | BoardLoaded (Maybe String) (Result Http.Error Board)
    | BoardChanged (Maybe String) Board
    | BoardUnchanged
    | AnswerPressed String String
    | LaterPressed String
    | TypedChanged String String
    | TypedUsed String
    | TypedKeyed String
    | SendPressed String
    | SendKeyed String
    | ClosePressed String
    | SuccessorPressed String
    | RemovePressed String
    | RemoveConfirmed String
    | RemoveDeclined
    | Tick Time.Posix
    | BacklogTick Time.Posix
    | BacklogLoaded (Result String Backlog)
    | BeadFocused Backlog.Ref
    | BeadMoved Backlog.Ref
    | ChoicesOpened Backlog.Ref
    | ChoicesClosed
    | PriorityChosen Backlog.Ref Int
    | TabOpened String
    | ClockRead Int
    | ReplyTimed Time.Posix
    | DetailToggled String String Bool
    | BriefingToggled String String Bool
    | WaitingToggled String Bool
    | LastMessageToggled String String Bool
    | UnitToggled String String
    | ProjectToggled String
    | WorkSessionPressed String String
    | BacklogProjectToggled String
    | BacklogLabelsTyped String
    | MessagePressed String String -- the session and the project of the line
    | MessageTyped String String -- the box's key and its text
    | MessageSubmitted String
    | MessageCancelled String
    | MessagesDismissed String -- the session
    | EntryReadPressed String -- the feed entry's id
    | RefusedMessageDismissed String -- the change's id
    | RenamePressed String String -- the session and the project of the line, "" from a stack
    | RenameTyped String
    | RenameSubmitted
    | RenameCancelled
    | CardFocused String
    | CardMoved String
    | GlideMeasured String (Maybe Float)
    | OptionKeyed String String
    | ParkKeyed String
    | UndoKeyed
    | ChangeReplied String Sync.Reply
    | RetryTicked
    | DetailsKeyed String
    | OptionDetailsKeyed String String
    | TypeKeyed String
    | TypingLeft String
    | ChipPressed String
    | FieldFocused String
    | FieldBlurred String
    | ReportOpened
    | ReportClosed
    | ReportTyped String
    | ShiftPressed String
    | ShiftReleased String
    | ReportFilesPicked (List Outbox.Attachment)
    | ReportSubmitted
    | ReportScrolled Scroll
    | ReportReplied String Outbox.Reply
    | ReportsListed (List Outbox.Stored)
    | ReportRead String Outbox.Record
    | ReportPutBack String
    | ReportDiscarded String
    | ReportLoaded (Result String Report)
    | BeadOpened String String
    | BeadLoaded String (Result String Bead)
    | EarlierPressed String String -- the follow-up's card id and the earlier card's
    | EarlierLoaded String (Result String Card) -- by the follow-up's card id
    | BeadHovered String String Piece.Anchor
    | BeadHoverEnded
    | BeadTitled String (Result String Bead)
    | BeadClosed
    | KeyListToggled
    | KeyListClosed
    | ReportListToggled
    | ReportListClosed
    | FileOpened String String (Maybe Int)
    | FileLoaded String String (Result String Piece.FileContent)
    | FileClosed
    | EscapePressed
    | LostThreadEscapable String
    | LostThreadClosed
    | ReportDraggedOver
    | PressStarted
    | PressEnded
    | NotifyPressed
    | SchedulerPressed Bool
    | PushFound (Maybe Push.Found)
    | PushTurnedOn Push.Subscription
    | PushTurnedOff Push.Subscription
    | PageServed String Msg
    | ReloadPressed
    | VisibilityChanged Browser.Events.Visibility
    | StartOpened
    | StartClosed
    | ProjectsLoaded (Result String (List String))
    | StartProjectPicked String
    | StartModePicked String
    | StartPromptTyped String
    | StartSubmitted
    | BeadTicked Backlog.Ref
    | SelectionStartPressed
    | CheckTimed { sent : Time.Posix, ended : Time.Posix } Msg
    | ConnectionTested Int ConnectionRecord.Finding
    | PageEventSeen { event : ConnectionRecord.Event, at : Time.Posix }
    | NoOp


main : Program Flags Model Msg
main =
    Browser.document
        { init = init
        , update = update
        , view = document
        , subscriptions = subscriptions
        }


{-| The board poll's interval in milliseconds. At most 1.5 s, so a new ask shows within 3 seconds (story 11).
-}
pollInterval : Float
pollInterval =
    1500


{-| The backlog's read interval in milliseconds. Each read runs bd list and bd
ready once per known project, so it is far longer than the board's.
-}
backlogInterval : Float
backlogInterval =
    15000


{-| How long, in milliseconds, the dialog of a lost thread ignores Esc, which the
owner may have pressed to leave the field that went.
-}
escapeIgnoredFor : Float
escapeIgnoredFor =
    500


subscriptions : Model -> Sub Msg
subscriptions model =
    if model.screen == "style-guide" then
        Sub.none

    else
        Sub.batch
            [ Sub.batch (List.map (\( interval, tick ) -> Time.every interval tick) ticks)
            , Browser.Events.onVisibilityChange VisibilityChanged
            , Browser.Events.onKeyDown (keyDecoder model)
            , Browser.Events.onKeyDown (cardKeyDecoder model)
            , Ports.reportStored reportStoredMsg
            , Ports.pushReported pushReportedMsg
            , Ports.screenAsked TabOpened
            , Ports.connectionTested connectionTestedMsg
            , Ports.pageEventSeen pageEventSeenMsg
            , if Sync.counting model.sync || Outbox.counting model.reports || Priorities.counting model.priorities || Start.counting model.start then
                Time.every 1000 (\_ -> RetryTicked)

              else
                Sub.none
            , pressSubscriptions model
            , if outsideClicksHeard model then
                Ports.clickedOutsideBead (\() -> BeadClosed)

              else
                Sub.none
            ]


{-| Whether a click outside the bead has anything to close: a bead panel is open,
whatever it shows, and not behind the dialog of a lost thread.
-}
outsideClicksHeard : Model -> Bool
outsideClicksHeard model =
    model.bead /= Nothing && model.lost == Nothing


{-| The page's reads by the clock, as each interval in milliseconds and the
message it sends: the board poll and the backlog's read, on every tab, as each
tab shows the count of ready beads.
-}
ticks : List ( Float, Time.Posix -> Msg )
ticks =
    [ ( pollInterval, Tick ), ( backlogInterval, BacklogTick ) ]


{-| The mouse events that matter: the start of a press while a card could change
shape before it ends, and the end of a press that recorded the shapes.
-}
pressesHeard : Model -> { start : Bool, release : Bool }
pressesHeard model =
    { start = focusedIsSettled model || Sync.unsettled model.sync
    , release = model.pressed /= Nothing
    }


{-| Heard only while a press can matter, so a report does not fill with every
click. A drag or a context menu takes the mouseup, so a move with no button down
ends the press too.
-}
pressSubscriptions : Model -> Sub Msg
pressSubscriptions model =
    let
        heard : { start : Bool, release : Bool }
        heard =
            pressesHeard model
    in
    Sub.batch
        [ if heard.start then
            Browser.Events.onMouseDown pressDecoder

          else
            Sub.none
        , if heard.release then
            Sub.batch
                [ Browser.Events.onMouseUp (Decode.succeed PressEnded)
                , Browser.Events.onMouseMove strayMoveDecoder
                ]

          else
            Sub.none
        ]


{-| Starts a press for the primary button only, as no other button clicks.
-}
pressDecoder : Decoder Msg
pressDecoder =
    Decode.field "button" Decode.int
        |> Decode.andThen
            (\button ->
                if button == 0 then
                    Decode.succeed PressStarted

                else
                    Decode.fail "not the primary button"
            )


{-| Ends the press on a mouse move with no button down; fails while one is down.
-}
strayMoveDecoder : Decoder Msg
strayMoveDecoder =
    Decode.field "buttons" Decode.int
        |> Decode.andThen
            (\buttons ->
                if buttons == 0 then
                    Decode.succeed PressEnded

                else
                    Decode.fail "a button is down"
            )


{-| Whether the focused card is answered or parked, so that it changes shape when
the focus leaves it.
-}
focusedIsSettled : Model -> Bool
focusedIsSettled model =
    model.focused
        |> Maybe.andThen (shownCard model)
        |> Maybe.map (\card -> answerOf (drawnCard model card) /= Piece.Open)
        |> Maybe.withDefault False


{-| How the press now starting finds every shown card drawn, so that each keeps
that shape until the release; nothing when no card could change shape, as none
can unless the page listens for the press or a card is drawn without controls.
During a press it records the shapes already held.
-}
recordPress : Model -> Maybe (Dict String Held)
recordPress model =
    let
        heard : { start : Bool, release : Bool }
        heard =
            pressesHeard model

        drawn : List ( String, Held )
        drawn =
            shownCardsInOrder model
                |> List.map
                    (\card ->
                        ( card.id
                        , { drawn = Piece.drawnAs (answerOf (drawnCard model card)) (placeOf model card)
                          , note = shownNote model card.id
                          }
                        )
                    )

        isBare : ( String, Held ) -> Bool
        isBare ( _, held ) =
            not (held.drawn.controls || held.drawn.folded)
    in
    if heard.start || heard.release || List.any isBare drawn then
        Just (Dict.fromList drawn)

    else
        Nothing


{-| The marks' lines the card shows: those a press holds, else the queue's.
-}
shownNote : Model -> String -> Note
shownNote model id =
    case Maybe.andThen (Dict.get id) model.pressed of
        Just held ->
            held.note

        Nothing ->
            Dict.get id model.marks
                |> Maybe.map (\mark -> { unsent = mark.unsent, sending = mark.sending, refused = mark.refused })
                |> Maybe.withDefault { unsent = False, sending = False, refused = Nothing }


{-| Opens the reporter on the key left of 1 (code Backquote, whatever the
layout) or on a typed ~, and toggles the key list on ?, outside a field and, for
?, not on a held key; Escape asks to close what is open, except while an answer
field has the cursor and no report box is open, when the card's Escape only
leaves the field. An event without a code still decodes by its key. The dialog
of a lost thread takes every key.
-}
keyDecoder : Model -> Decoder Msg
keyDecoder model =
    case model.lost of
        Just lost ->
            lostThreadKeyDecoder lost

        Nothing ->
            unlostKeyDecoder model


{-| With the dialog of a lost thread open, Esc closes it, once it has been open
for escapeIgnoredFor and unless the key is held down from before; no other key
does anything.
-}
lostThreadKeyDecoder : LostThread -> Decoder Msg
lostThreadKeyDecoder lost =
    Keys.event
        |> Decode.andThen
            (\named ->
                if lost.escapable && Maybe.andThen (Keys.lookup Keys.Page) named == Just Keys.Close then
                    notRepeated |> Decode.map (\() -> LostThreadClosed)

                else
                    Decode.fail "the dialog takes this key"
            )


unlostKeyDecoder : Model -> Decoder Msg
unlostKeyDecoder model =
    if model.screen == "backlog" && model.choosing /= Nothing then
        -- Outside a field and the start form, the open choices take every key.
        Decode.maybe (outsideStartForm |> Decode.andThen (\() -> outsideFields))
            |> Decode.andThen
                (\outside ->
                    if outside == Nothing then
                        pageKeyDecoder model

                    else
                        Decode.fail "the open choices take this key"
                )

    else
        pageKeyDecoder model


pageKeyDecoder : Model -> Decoder Msg
pageKeyDecoder model =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (Keys.lookup Keys.Page) of
                    Just Keys.OpenReport ->
                        outsideFields |> Decode.map (\() -> ReportOpened)

                    Just Keys.ToggleKeyList ->
                        keyedOnce |> Decode.map (\() -> KeyListToggled)

                    Just Keys.Close ->
                        if model.typing /= Nothing && model.reporter == Nothing then
                            Decode.fail "the card's Escape leaves the field"

                        else
                            Decode.succeed EscapePressed

                    _ ->
                        Decode.fail "not a page key"
            )


{-| The decoder for the keys of what has the focus: a card's on the threads, a
bead's on the backlog. It skips keys typed in fields and keys with Ctrl, Alt or
Meta held, and keys on the focused start form. The dialog of a lost thread
leaves it none.
-}
cardKeyDecoder : Model -> Decoder Msg
cardKeyDecoder model =
    outsideStartForm
        |> Decode.andThen
            (\() ->
                case ( model.lost, model.screen ) of
                    ( Just _, _ ) ->
                        Decode.fail "the dialog takes this key"

                    ( Nothing, "board" ) ->
                        shownCardKeyDecoder model

                    ( Nothing, "backlog" ) ->
                        case model.choosing of
                            Just bead ->
                                choiceKeyDecoder bead

                            Nothing ->
                                beadKeyDecoder model

                    _ ->
                        Decode.fail "this screen shows no card or bead"
            )


{-| With a bead's choices open, a digit of theirs sets its priority and any
other key closes them. A modifier pressed on its own leaves them open, as the
key typed with it decides.
-}
choiceKeyDecoder : Backlog.Ref -> Decoder Msg
choiceKeyDecoder bead =
    Decode.field "key" Decode.string
        |> Decode.andThen
            (\pressed ->
                if List.member pressed [ "Shift", "Control", "Alt", "Meta", "AltGraph" ] then
                    Decode.fail "a modifier alone is not a choice"

                else
                    Keys.event
            )
        |> Decode.andThen
            (\named -> keyedOnce |> Decode.map (\() -> choiceKeyed bead named))


choiceKeyed : Backlog.Ref -> Maybe String -> Msg
choiceKeyed bead named =
    case named |> Maybe.andThen String.toInt of
        Just priority ->
            if priority >= 0 && priority <= 4 then
                PriorityChosen bead priority

            else
                ChoicesClosed

        Nothing ->
            ChoicesClosed


beadKeyDecoder : Model -> Decoder Msg
beadKeyDecoder model =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (Keys.lookup Keys.Bead) of
                    Just Keys.NextBead ->
                        beadMove model 1

                    Just Keys.PreviousBead ->
                        beadMove model -1

                    Just Keys.Priority ->
                        case focusedListedBead model of
                            Just bead ->
                                keyedOnce |> Decode.map (\() -> ChoicesOpened bead)

                            Nothing ->
                                Decode.fail "no bead is focused"

                    _ ->
                        Decode.fail "not a bead key"
            )


beadMove : Model -> Int -> Decoder Msg
beadMove model offset =
    keyedOutsideFields
        |> Decode.andThen
            (\() ->
                case beadAfter model offset of
                    Just bead ->
                        Decode.succeed (BeadMoved bead)

                    Nothing ->
                        Decode.fail "no bead to move to"
            )


{-| The bead `offset` places from the focused one, clamped to the list's ends;
the first bead when nothing listed is focused.
-}
beadAfter : Model -> Int -> Maybe Backlog.Ref
beadAfter model offset =
    let
        beads : List Backlog.Ref
        beads =
            List.map Tuple.first (listedBeads model)
    in
    case focusedListedBead model of
        Just focused ->
            neighbour focused offset beads

        Nothing ->
            List.head beads


focusedListedBead : Model -> Maybe Backlog.Ref
focusedListedBead model =
    model.focusedBead
        |> Maybe.andThen
            (\focused ->
                if isListed model focused then
                    Just focused

                else
                    Nothing
            )


isListed : Model -> Backlog.Ref -> Bool
isListed model bead =
    priorityOf model bead /= Nothing


{-| The priority the bead shows; Nothing when the backlog does not list it.
-}
priorityOf : Model -> Backlog.Ref -> Maybe Int
priorityOf model bead =
    listedBeads model
        |> List.filter (Tuple.first >> (==) bead)
        |> List.head
        |> Maybe.map (Tuple.second >> .priority)


{-| The backlog's beads and epics as drawn, top to bottom: none of a folded
project.
-}
listedBeads : Model -> List ( Backlog.Ref, Backlog.Item )
listedBeads model =
    searchedProjects model
        |> List.filter (\( project, _ ) -> not (Set.member project.project model.foldedBacklogProjects))
        |> List.concatMap
            (\( project, found ) ->
                List.map (\item -> ( { project = project.project, id = item.id }, item )) (Backlog.inOrder found.beads)
            )


{-| The projects the backlog draws, each with what the search leaves of its
beads. While searching, one with no match is left out, unless it could not be
read.
-}
searchedProjects : Model -> List ( Backlog.Project, Backlog.Found )
searchedProjects model =
    drawnProjects model
        |> List.map (\project -> ( project, Backlog.find model.backlogLabels project.beads ))
        |> List.filter (\( project, found ) -> not (searching model) || project.error /= Nothing || found.matches > 0)


searching : Model -> Bool
searching model =
    String.trim model.backlogLabels /= ""


drawnProjects : Model -> List Backlog.Project
drawnProjects model =
    List.map (Priorities.laidOver model.priorities) (projectsOf model.backlog)


shownCardKeyDecoder : Model -> Decoder Msg
shownCardKeyDecoder model =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (\key -> firstOf [ Keys.lookup Keys.Card key, Keys.lookup Keys.Page key ]) of
                    Just action ->
                        actionKeyed model action

                    Nothing ->
                        Decode.fail "not a card key"
            )


firstOf : List (Maybe a) -> Maybe a
firstOf options =
    List.filterMap identity options |> List.head


{-| The decoder of a key's action; fails for the actions that keyDecoder takes.
-}
actionKeyed : Model -> Keys.Action -> Decoder Msg
actionKeyed model action =
    case action of
        Keys.NextCard ->
            cardMove model 1

        Keys.PreviousCard ->
            cardMove model -1

        Keys.NextStack ->
            stackMove model 1

        Keys.PreviousStack ->
            stackMove model -1

        Keys.Park ->
            parkKeyed model

        Keys.GoBack ->
            keyedOnce |> Decode.map (\() -> UndoKeyed)

        Keys.TypeAnswer ->
            typeKeyed model

        Keys.Send ->
            sendKeyed model

        Keys.Leave ->
            typingLeft model

        Keys.Details ->
            detailsKeyed model

        Keys.OptionDetails index ->
            optionDetailsKeyed model index

        Keys.PickOption index ->
            optionKeyed model index

        Keys.OpenReport ->
            Decode.fail "keyDecoder takes this key"

        Keys.ToggleKeyList ->
            Decode.fail "keyDecoder takes this key"

        Keys.Close ->
            Decode.fail "keyDecoder takes this key"

        Keys.Use ->
            Decode.fail "the answer field takes this key"

        Keys.NextBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.PreviousBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.Priority ->
            Decode.fail "beadKeyDecoder takes this key"


{-| Starts typing in the focused card's field; fails when nothing is focused.
-}
typeKeyed : Model -> Decoder Msg
typeKeyed model =
    case model.focused of
        Just focused ->
            keyedOnce |> Decode.map (\() -> TypeKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Leaves the field being typed in, unless Ctrl, Alt or Meta is held; fails
when no field is being typed in.
-}
typingLeft : Model -> Decoder Msg
typingLeft model =
    case model.typing of
        Just card ->
            noModifiers |> Decode.map (\() -> TypingLeft card)

        Nothing ->
            Decode.fail "no field is being typed in"


{-| Puts the focused card off; fails when nothing is focused.
-}
parkKeyed : Model -> Decoder Msg
parkKeyed model =
    case model.focused of
        Just focused ->
            keyedOnce |> Decode.map (\() -> ParkKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Sends the focused card's session; fails when no shown card is focused or
its session has nothing to send.
-}
sendKeyed : Model -> Decoder Msg
sendKeyed model =
    case model.focused |> Maybe.andThen (sendableSessionOf model) of
        Just session ->
            keyedOnce |> Decode.map (\() -> SendKeyed session)

        Nothing ->
            Decode.fail "no focused card has an answered card in its stack to send"


{-| The session of a shown card, when that session has answers to send.
-}
sendableSessionOf : Model -> String -> Maybe String
sendableSessionOf model id =
    model.board.sessions
        |> List.filter (\s -> List.any (\c -> c.id == id && not (Board.isGone (drawnCard model c))) s.cards)
        |> List.map .session
        |> List.filter (\session -> cardsToSend model session /= Nothing)
        |> List.head


{-| The ids of the cards the page draws as answered in the session's stack;
Nothing when there is none, or while its Send is pending.
-}
cardsToSend : Model -> String -> Maybe (List String)
cardsToSend model session =
    let
        answered : List String
        answered =
            model.board.sessions
                |> List.filter (\s -> s.session == session)
                |> List.concatMap .cards
                |> List.filter (\c -> (drawnCard model c).status == Answered)
                |> List.map .id
    in
    if Sync.sending session model.sync /= Nothing || List.isEmpty answered then
        Nothing

    else
        Just answered


{-| Opens or closes the focused card's details; fails when nothing is focused
or the card has no details.
-}
detailsKeyed : Model -> Decoder Msg
detailsKeyed model =
    case model.focused |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard model id)) of
        Just ( focused, card ) ->
            if List.isEmpty card.details then
                Decode.fail "the card has no details"

            else
                keyedOnce |> Decode.map (\() -> DetailsKeyed focused)

        Nothing ->
            Decode.fail "no card with details is focused"


{-| Shows the details of the focused card's option at the index; fails when the
card is not shown, has no such option or no detail names it.
-}
optionDetailsKeyed : Model -> Int -> Decoder Msg
optionDetailsKeyed model index =
    case model.focused |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard model id)) of
        Just ( focused, card ) ->
            case List.head (List.drop index card.options) of
                Just option ->
                    if List.any (\d -> d.option == Just option) card.details then
                        keyedOnce |> Decode.map (\() -> OptionDetailsKeyed focused option)

                    else
                        Decode.fail "no detail is for that option"

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| Picks the focused card's option at the index.
-}
optionKeyed : Model -> Int -> Decoder Msg
optionKeyed model index =
    case model.focused of
        Just focused ->
            case List.head (List.drop index (optionsOf model focused)) of
                Just option ->
                    keyedOnce |> Decode.map (\() -> OptionKeyed focused option)

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| The options of a shown card; none when the card is not shown.
-}
optionsOf : Model -> String -> List String
optionsOf model id =
    shownCard model id
        |> Maybe.map .options
        |> Maybe.withDefault []


{-| The card with the id, when it is shown.
-}
shownCard : Model -> String -> Maybe Board.Card
shownCard model id =
    shownCardsInOrder model
        |> List.filter (\c -> c.id == id)
        |> List.head


cardMove : Model -> Int -> Decoder Msg
cardMove model offset =
    keyedOutsideFields
        |> Decode.andThen
            (\() ->
                case cardAfter model offset of
                    Just card ->
                        Decode.succeed (CardMoved card)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


{-| Succeeds only when no Ctrl, Alt or Meta is held and the key is not typed in a field.
-}
keyedOutsideFields : Decoder ()
keyedOutsideFields =
    noModifiers |> Decode.andThen (\() -> outsideFields)


{-| Succeeds only on a keydown that is not an auto-repeat, outside fields and
without Ctrl, Alt or Meta, so that holding an action key acts once.
-}
keyedOnce : Decoder ()
keyedOnce =
    keyedOutsideFields |> Decode.andThen (\() -> notRepeated)


{-| Succeeds only on a keydown that is not an auto-repeat.
-}
notRepeated : Decoder ()
notRepeated =
    Decode.oneOf [ Decode.field "repeat" Decode.bool, Decode.succeed False ]
        |> Decode.andThen
            (\repeated ->
                if repeated then
                    Decode.fail "the key is held down"

                else
                    Decode.succeed ()
            )


{-| Succeeds only when no Ctrl, Alt or Meta is held.
-}
noModifiers : Decoder ()
noModifiers =
    Decode.map3 (\ctrl alt meta -> ctrl || alt || meta)
        (heldKey "ctrlKey")
        (heldKey "altKey")
        (heldKey "metaKey")
        |> Decode.andThen
            (\modified ->
                if modified then
                    Decode.fail "a modifier is held"

                else
                    Decode.succeed ()
            )


heldKey : String -> Decoder Bool
heldKey field =
    Decode.oneOf [ Decode.field field Decode.bool, Decode.succeed False ]


{-| The shown card ids of each stack, in page order.
-}
stacks : Model -> List (List String)
stacks model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.map (Tuple.second >> List.concatMap (Tuple.second >> List.map .id))


{-| The first card of the stack `offset` places from the focused card's stack;
the focused card itself when that is past the first or last stack; the Start
here card when nothing shown is focused.
-}
stackMove : Model -> Int -> Decoder Msg
stackMove model offset =
    keyedOutsideFields
        |> Decode.andThen
            (\() ->
                let
                    all : List (List String)
                    all =
                        stacks model

                    target : Maybe String
                    target =
                        model.focused
                            |> Maybe.andThen
                                (\focused ->
                                    all
                                        |> List.indexedMap Tuple.pair
                                        |> List.filter (Tuple.second >> List.member focused)
                                        |> List.head
                                        |> Maybe.map Tuple.first
                                )
                            |> Maybe.andThen
                                (\i ->
                                    if i + offset < 0 || i + offset >= List.length all then
                                        model.focused

                                    else
                                        List.drop (i + offset) all |> List.head |> Maybe.andThen List.head
                                )
                            |> orElse (startHere model)
                in
                case target of
                    Just card ->
                        Decode.succeed (CardMoved card)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


orElse : Maybe a -> Maybe a -> Maybe a
orElse fallback first =
    case first of
        Just _ ->
            first

        Nothing ->
            fallback


{-| The card `offset` places from the focused one in its stack, clamped to the
stack's ends; the Start here card when nothing is focused.
-}
cardAfter : Model -> Int -> Maybe String
cardAfter model offset =
    case model.focused of
        Nothing ->
            startHere model

        Just focused ->
            stacks model
                |> List.filter (List.member focused)
                |> List.head
                |> Maybe.map (neighbour focused offset)
                |> Maybe.withDefault (startHere model)


neighbour : a -> Int -> List a -> Maybe a
neighbour focused offset ids =
    ids
        |> List.indexedMap Tuple.pair
        |> List.filter (\( _, id ) -> id == focused)
        |> List.head
        |> Maybe.map (\( i, _ ) -> i + offset |> clamp 0 (List.length ids - 1))
        |> Maybe.andThen (\i -> List.head (List.drop i ids))


{-| Succeeds only when the key event's target is not the start form itself,
which holds the focus while its start waits.
-}
outsideStartForm : Decoder ()
outsideStartForm =
    Decode.oneOf [ Decode.at [ "target", "id" ] Decode.string, Decode.succeed "" ]
        |> Decode.andThen
            (\target ->
                if target == "start-box" then
                    Decode.fail "the start form has the focus"

                else
                    Decode.succeed ()
            )


{-| Succeeds only when the key event's target is not a field being typed in:
not an input, textarea or select, and not content-editable. A checkbox is an
input nothing is typed in.
-}
outsideFields : Decoder ()
outsideFields =
    Decode.at [ "target", "tagName" ] Decode.string
        |> Decode.andThen
            (\tag ->
                Decode.map2 Tuple.pair
                    (Decode.at [ "target", "isContentEditable" ] Decode.bool)
                    (Decode.oneOf [ Decode.at [ "target", "type" ] Decode.string, Decode.succeed "" ])
                    |> Decode.andThen
                        (\( editable, kind ) ->
                            if editable || (List.member tag [ "INPUT", "TEXTAREA", "SELECT" ] && kind /= "checkbox") then
                                Decode.fail "typing in a field"

                            else
                                Decode.succeed ()
                        )
            )


init : Flags -> ( Model, Cmd Msg )
init flags =
    let
        model : Model
        model =
            { page = flags.page
            , screen = flags.view
            , board = { seq = 0, home = "", prefixes = [], sessions = [], units = [], running = [], undo = Nothing, notifications = Nothing, schedulerOn = False, schedulerRuns = [], feed = [], reports = [] }
            , backlog = Nothing
            , layout = Layout.empty
            , slots = []
            , workSlots = []
            , messageBoxes = []
            , renameBox = Nothing
            , places = Dict.empty
            , groupKeys = Dict.empty
            , boardTag = Nothing
            , boardRestored = False
            , boardArrived = False
            , typed = Dict.empty
            , open = Set.empty
            , openUnits = Set.empty
            , foldedProjects = Set.empty
            , foldedBacklogProjects = Set.empty
            , backlogLabels = ""
            , optionDetails = Dict.empty
            , earlier = Dict.empty
            , focused = Nothing
            , focusedBead = Nothing
            , choosing = Nothing
            , ticked = []
            , typing = Nothing
            , pressed = Nothing
            , history = []
            , restoring = flags.report
            , notice = Nothing
            , reporter = Nothing
            , bead = Nothing
            , beadTitles = Dict.empty
            , beadsInFlight = Set.empty
            , beadsTried = Set.empty
            , titleAwaited = Nothing
            , openBriefings = Set.empty
            , openWaiting = Set.empty
            , openMessages = Set.empty
            , beadHover = Nothing
            , file = Nothing
            , scrollPending = False
            , scrollAwaitsSend = Nothing
            , keyList = False
            , reportList = False
            , sync = Sync.fromStorage (storedAtStart flags)
            , reports = Outbox.empty
            , marks = Dict.empty
            , priorities = initialPriorities flags
            , connection = Connection.initial
            , push = Nothing
            , pageBuild = flags.pageBuild
            , pageCommit = flags.pageCommit
            , newerPage = False
            , touch = flags.touch
            , shiftHeld = Set.empty
            , shiftPressed = Set.empty
            , start = Start.fromStorage (storedAtStart flags)
            , removing = Nothing
            , lost = Nothing
            , connectionRecord = connectionRecordAtStart flags
            }
    in
    if model.screen == "style-guide" then
        ( model, Cmd.none )

    else
        -- A message kept in storage has its line before the first board.
        ( settleWork model
        , storingFirst (unsentWritesAtStart flags)
            (Cmd.batch
                [ storeReports (reportStoreAtStart flags)
                , commandsFor model Started
                , readClock
                , connectionRecordWriteAtStart flags |> Maybe.map (storingConnection (connectionRecordTidyAtStart flags)) |> Maybe.withDefault Cmd.none
                ]
            )
        )


{-| The record of this load; a page that does not take up storage keeps none.
-}
connectionRecordAtStart : Flags -> Maybe ConnectionRecord.Record
connectionRecordAtStart flags =
    if startsFromStorage flags then
        Just (ConnectionRecord.init flags.page flags.connection)

    else
        Nothing


{-| This load as the page writes it to storage when it starts.
-}
connectionRecordWriteAtStart : Flags -> Maybe Encode.Value
connectionRecordWriteAtStart =
    connectionRecordAtStart >> Maybe.map ConnectionRecord.load


{-| The kept text the page was given as it started, and the loads of that text
with this one, which leaves out those that cannot be read.
-}
connectionRecordTidyAtStart : Flags -> Maybe { was : Maybe String, tidied : String }
connectionRecordTidyAtStart flags =
    connectionRecordAtStart flags
        |> Maybe.map (\record -> { was = flags.connection.kept, tidied = Encode.encode 0 (ConnectionRecord.report record) })


{-| Has the shell write this load. tidy is given with the write at the start.
-}
storingConnection : Maybe { was : Maybe String, tidied : String } -> Encode.Value -> Cmd msg
storingConnection tidy load =
    let
        start : { was : Maybe String, tidied : String } -> Encode.Value
        start { was, tidied } =
            Encode.object
                [ ( "was", was |> Maybe.map Encode.string |> Maybe.withDefault Encode.null )
                , ( "tidied", Encode.string tidied )
                ]
    in
    Ports.storeConnection
        (Encode.object
            [ ( "load", load )
            , ( "start", tidy |> Maybe.map start |> Maybe.withDefault Encode.null )
            ]
        )


{-| This load to write, when the message changes it.
-}
connectionRecordWriteFor : Model -> Msg -> Maybe Encode.Value
connectionRecordWriteFor model msg =
    changedLoad model.connectionRecord (Tuple.first (update msg model)).connectionRecord


changedLoad : Maybe ConnectionRecord.Record -> Maybe ConnectionRecord.Record -> Maybe Encode.Value
changedLoad before after =
    if before == after then
        Nothing

    else
        Maybe.map ConnectionRecord.load after


{-| The run of failed checks to test, when the message makes a test due.
-}
connectionRecordTestFor : Model -> Msg -> Maybe Int
connectionRecordTestFor model msg =
    Tuple.second (connectionRecordAfter msg model.connectionRecord)


{-| The record after the message, and the run a test is then due for.
-}
connectionRecordAfter : Msg -> Maybe ConnectionRecord.Record -> ( Maybe ConnectionRecord.Record, Maybe Int )
connectionRecordAfter msg held =
    case held of
        Just record ->
            Tuple.mapFirst Just (addToConnectionRecord msg record)

        Nothing ->
            ( Nothing, Nothing )


addToConnectionRecord : Msg -> ConnectionRecord.Record -> ( ConnectionRecord.Record, Maybe Int )
addToConnectionRecord msg record =
    case msg of
        CheckTimed times reply ->
            case failedCheck reply of
                Just outcome ->
                    ConnectionRecord.failed outcome times record

                Nothing ->
                    ( ConnectionRecord.answered times.ended record, Nothing )

        PageEventSeen seen ->
            ( ConnectionRecord.happened seen.event seen.at record, Nothing )

        ConnectionTested run finding ->
            ( ConnectionRecord.tested run finding record, Nothing )

        _ ->
            ( record, Nothing )


{-| How a check's reply failed; Nothing for an answer.
-}
failedCheck : Msg -> Maybe ConnectionRecord.Outcome
failedCheck reply =
    case reply of
        PageServed _ served ->
            failedCheck served

        BoardLoaded _ (Err error) ->
            Connection.outcome error

        _ ->
            Nothing


{-| Asks for the page's zone, which the time of the last reply is shown in.
-}
readClock : Cmd Msg
readClock =
    Task.map2 (\zone time -> ClockRead (Connection.zoneOffset zone time)) Time.here Time.now
        |> Task.perform identity


{-| What the page takes from storage, on every tab's page; restoring a report
triggers nothing, so it leaves storage alone.
-}
storedAtStart : Flags -> String
storedAtStart flags =
    if startsFromStorage flags then
        Maybe.withDefault "" flags.unsent

    else
        ""


{-| The writes to the storage of what is not yet sent that loading the page
causes.
-}
unsentWritesAtStart : Flags -> List Encode.Value
unsentWritesAtStart flags =
    Start.loadWrites (storedAtStart flags)


{-| The stored priority changes, kept and left alone as storedAtStart's are.
-}
initialPriorities : Flags -> Priorities.Queue
initialPriorities flags =
    if startsFromStorage flags then
        Priorities.fromStorage (Maybe.withDefault "" flags.unsent)

    else
        Priorities.empty


{-| The operations on the stored reports that the page starts with: every tab's
page lists them.
-}
reportStoreAtStart : Flags -> List Encode.Value
reportStoreAtStart flags =
    if startsFromStorage flags then
        [ Encode.object [ ( "list", Encode.bool True ) ] ]

    else
        []


{-| Whether the page takes up what storage holds: not while it restores a
report, nor as the style guide. keepsRecord in the page's shell must match this.
-}
startsFromStorage : Flags -> Bool
startsFromStorage flags =
    flags.report == Nothing && flags.view /= "style-guide"


{-| The messages the history keeps, oldest first.
-}
messages : Model -> List Msg
messages model =
    List.reverse model.history


{-| Folds the messages through update in order, dropping every command.
-}
restore : List Msg -> Model -> Model
restore msgs model =
    List.foldl (\msg m -> update msg m |> Tuple.first) model msgs


update : Msg -> Model -> ( Model, Cmd Msg )
update msg model =
    let
        ( next, cmd ) =
            updatePage msg model

        ( record, testDue ) =
            connectionRecordAfter msg next.connectionRecord
    in
    ( { next | connectionRecord = record }
    , besideConnectionRecordCommands
        (List.filterMap identity
            [ Maybe.map (storingConnection Nothing) (changedLoad model.connectionRecord record)
            , Maybe.map Ports.testConnection testDue
            ]
        )
        cmd
    )


{-| The page's command beside the record's; with none of the record's, the
page's itself.
-}
besideConnectionRecordCommands : List (Cmd Msg) -> Cmd Msg -> Cmd Msg
besideConnectionRecordCommands commands cmd =
    if List.isEmpty commands then
        cmd

    else
        Cmd.batch (cmd :: commands)


{-| What the message does to the page, the record apart. A message that is only
the record's leaves the page as it is.
-}
updatePage : Msg -> Model -> ( Model, Cmd Msg )
updatePage msg model =
    case msg of
        CheckTimed _ reply ->
            updatePage reply model

        ConnectionTested _ _ ->
            ( model, Cmd.none )

        PageEventSeen _ ->
            ( model, Cmd.none )

        PageServed id reply ->
            updateUnwrapped reply { model | newerPage = id /= model.pageBuild }

        _ ->
            updateUnwrapped msg model


{-| `update` for any message but PageServed.
-}
updateUnwrapped : Msg -> Model -> ( Model, Cmd Msg )
updateUnwrapped msg model =
    let
        acted : Model
        acted =
            endPressOnKey msg (discardRestored msg model)

        ( changed, stepped ) =
            step msg acted

        next : Model
        next =
            followTicks changed

        cmd : Cmd Msg
        cmd =
            case cardToScroll msg acted next of
                Just ( card, motion ) ->
                    Cmd.batch [ stepped, stopBefore msg, scrollToCard motion card (openedSections msg acted next) ]

                Nothing ->
                    case stackToScroll msg of
                        -- A stack or a session's line is only ever jumped to: the owner asked.
                        Just ( stackId, _ ) ->
                            Cmd.batch [ stepped, stopBefore msg, jumpTo stackId ]

                        Nothing ->
                            stepped

        marked : Model
        marked =
            forgetFirstPrompts (dropStaleQuestion (settleWork (closeGoneRenameBox (forgetSlots model (updateSlots (layoutAgainIfNeeded model (markCards (unmarkChangedBoxes acted next))))))))

        timed : Cmd Msg
        timed =
            if asksReplyTime msg then
                Cmd.batch [ cmd, Task.perform ReplyTimed Time.now ]

            else
                cmd
    in
    ( if isRecorded model msg then
        { marked | history = trimmedHistory model.board (recorded msg :: marked.history) }

      else
        marked
    , storingFirst (unsentWrites msg model marked) (holdingFeed model marked timed)
    )


{-| The command, after one that has the shell hold the feed's place when the
entries the page shows as unread are other ones than before.
-}
holdingFeed : Model -> Model -> Cmd Msg -> Cmd Msg
holdingFeed before model cmd =
    let
        ids : Model -> List String
        ids shown =
            List.map .id (Sync.unreadEntries shown.board.feed shown.sync)
    in
    if ids before == ids model then
        cmd

    else
        Cmd.batch [ Ports.holdFeed (), cmd ]


{-| Lays the page out again when the message changed the marks, which hide and
show cards, or the stacks shown as removed, whose line can go with no new board.
-}
layoutAgainIfNeeded : Model -> Model -> Model
layoutAgainIfNeeded before model =
    if before.marks /= model.marks || removedStacks before /= removedStacks model then
        layoutDrawn model

    else
        model


{-| Brings the layout up to the cards the page draws, so that the order the
keyboard goes holds no hidden card. A stack shown as removed keeps its cards
here, so that a refused remove finds them in their places.
-}
layoutDrawn : Model -> Model
layoutDrawn model =
    let
        layout : Layout
        layout =
            Layout.updateKeeping (removedStacks model) (List.map (drawnSession model) model.board.sessions) model.layout
    in
    { model | layout = layout, groupKeys = Layout.groupKeys model.groupKeys layout }


{-| Brings the slots up to what the page now shows.
-}
updateSlots : Model -> Model
updateSlots model =
    { model | slots = Slots.update (List.map (seenProject model) (shownLanes model)) model.slots }


seenProject : Model -> ( String, List ( String, Entry ) ) -> Slots.Seen
seenProject model ( project, entries ) =
    let
        seenGroup : ( Card, List Card ) -> Slots.Seen
        seenGroup ( first, cards ) =
            Slots.Seen (groupKeyOf model first) (List.map (\c -> Slots.Seen c.id []) cards)

        seenEntry : ( String, Entry ) -> Slots.Seen
        seenEntry ( session, entry ) =
            case entry of
                Stacked _ groups ->
                    Slots.Seen session (List.map seenGroup groups)

                Gone _ ->
                    Slots.Seen session []
    in
    Slots.Seen project (List.map seenEntry entries)


{-| Drops the empty slots when the message put a board on the page and found no
shown card focused: a card that is not drawn has no field to blur. With the
rename box open on a stack they stay, as dropping one would move the stack and
take the cursor from the box.
-}
forgetSlots : Model -> Model -> Model
forgetSlots before model =
    if (before.focused |> Maybe.andThen (shownCard before)) == Nothing && Maybe.map .project model.renameBox /= Just "" && before.board /= model.board then
        { model | slots = Slots.forget model.slots }

    else
        model


{-| The Work tab's tree: the board's units and running sessions, with the
messages not picked up and the open boxes.
-}
workTree : Model -> List WorkTree.Project
workTree model =
    WorkTree.buildKeeping (Sync.refusedRenames model.sync) (workExtra model) (drawnBoard model)


workExtra : Model -> WorkTree.Extra
workExtra model =
    { messages = Sync.messages model.board model.sync, boxes = model.messageBoxes, places = model.places, removals = Sync.removals model.board model.sync }


{-| Brings the open boxes' names and projects and the Work tab's slots up to the
tree the page now shows. With no box open on the tab the slots are made anew, so that the
page holds the lines in the order shown; with one, a line stays where it was
drawn, as moving it would take the cursor from its box.
-}
settleWork : Model -> Model
settleWork model =
    let
        tree : List WorkTree.Project
        tree =
            workTree model

        boxes : List WorkTree.Box
        boxes =
            List.map (boxAsShown tree) model.messageBoxes

        seen : List Slots.Seen
        seen =
            List.map (\p -> Slots.Seen p.name (List.map (\n -> Slots.Seen (lineName boxes n) []) p.sessions)) tree

        kept : List Slots.Slot
        kept =
            if List.isEmpty boxes && Maybe.withDefault "" (Maybe.map .project model.renameBox) == "" then
                []

            else
                model.workSlots
    in
    { model | messageBoxes = boxes, workSlots = Slots.update seen kept }


{-| The box with the name and project of the line it shows on.
-}
boxAsShown : List WorkTree.Project -> WorkTree.Box -> WorkTree.Box
boxAsShown tree box =
    tree
        |> List.concatMap (\p -> List.map (Tuple.pair p.name) p.sessions)
        |> List.filter (\( _, node ) -> Maybe.map .key node.box == Just box.key)
        |> List.head
        |> Maybe.map (\( project, node ) -> { box | project = project, name = node.label })
        |> Maybe.withDefault box


{-| What a line's slot goes by: its session's box key while a box is open for it,
so that the line stays put when the session gets a new id; else its session's
id, marked when another session's box has that key.
-}
lineName : List WorkTree.Box -> WorkTree.SessionNode -> String
lineName boxes node =
    case List.head (List.filter (\b -> b.session == node.id) boxes) of
        Just box ->
            box.key

        Nothing ->
            if List.any (\b -> b.key == node.id) boxes then
                node.id ++ " "

            else
                node.id


{-| What the session's stack, or with a project its Work line there, shows of
its name. The refusal of a former id of the session shows too.
-}
namingOf : Model -> { session : String, project : String } -> String -> Piece.Naming Msg
namingOf model place name =
    { name = name
    , onRename =
        if renamable model place.session then
            Just (RenamePressed place.session place.project)

        else
            Nothing
    , box =
        model.renameBox
            |> Maybe.andThen
                (\box ->
                    if box.session == place.session && box.project == place.project then
                        Just
                            { text = box.text
                            , onType = RenameTyped
                            , onSave = RenameSubmitted
                            , onCancel = RenameCancelled
                            , shift = shiftKey model renameBoxKey
                            }

                    else
                        Nothing
                )
    , unsent = Sync.renameUnsent place.session model.sync
    , refused =
        Sync.refusedRenames model.sync
            |> List.filter (\r -> place.session == r.session || (place.project /= "" && place.session == Board.lineId model.board.running r.session))
            |> List.head
            |> Maybe.map (\r -> { why = r.why, typed = r.typed })
    }


{-| Whether docket takes a message for the session, and no remove of it is
pending or taken.
-}
renamable : Model -> String -> Bool
renamable model session =
    List.any (\r -> r.session == session && r.takesMessages) model.board.running
        && List.all (\r -> r.refused /= Nothing) (WorkTree.removalsOf model.board.running (Sync.removals model.board model.sync) session)


{-| What the session's stack calls it, with the owner's new name for it.
-}
calledNow : Model -> Session -> String
calledNow model session =
    Maybe.withDefault (headingOf session) (Dict.get session.session (Sync.newNames model.sync))


{-| The name the page shows for the session on its stack, or with a project on
its Work line.
-}
shownName : Model -> { a | session : String, project : String } -> String
shownName model place =
    let
        shown : Maybe String
        shown =
            if place.project == "" then
                model.board.sessions
                    |> List.filter (\s -> s.session == place.session)
                    |> List.head
                    |> Maybe.map (calledNow model)

            else
                workLabel model place.session
    in
    Maybe.withDefault place.session shown


{-| What submitting the open rename box does: nothing new, for an empty name or
the one shown; nothing yet, for one that is too long; or that rename.
-}
type Submission
    = NothingNew
    | TooLong
    | NewName { session : String, name : String, old : String, project : String }


submission : Model -> Maybe Submission
submission model =
    model.renameBox
        |> Maybe.map
            (\box ->
                let
                    typedName : String
                    typedName =
                        String.trim box.text

                    old : String
                    old =
                        shownName model box
                in
                if typedName == "" || typedName == String.trim old then
                    NothingNew

                else if Piece.nameTooLong typedName then
                    TooLong

                else
                    NewName { session = box.session, name = typedName, old = old, project = box.project }
            )


{-| Closes the rename box whose stack or Work line the page no longer shows.
-}
closeGoneRenameBox : Model -> Model
closeGoneRenameBox model =
    let
        shows : RenameBox -> Bool
        shows box =
            if box.project == "" then
                hasStack model box.session

            else
                workTree model
                    |> List.any (\p -> p.name == box.project && List.any (\n -> n.id == box.session) p.sessions)
    in
    if Maybe.map shows model.renameBox == Just False then
        { model | renameBox = Nothing }

    else
        model


{-| Opens an empty box on the session's line in this project and puts the cursor
in it; nothing for a session that has one.
-}
openMessageBox : String -> String -> Model -> ( Model, Cmd Msg )
openMessageBox session project model =
    if List.any (\b -> b.session == session) model.messageBoxes then
        ( model, Cmd.none )

    else
        let
            name : String
            name =
                workTree model
                    |> List.concatMap .sessions
                    |> List.filter (\n -> n.id == session)
                    |> List.head
                    |> Maybe.map .label
                    |> Maybe.withDefault ""

            box : WorkTree.Box
            box =
                { key = unusedBoxKey model.messageBoxes session, session = session, name = name, project = project, text = "" }
        in
        ( { model | messageBoxes = model.messageBoxes ++ [ box ] }
        , Task.attempt (\_ -> NoOp) (Dom.focus ("message-box-" ++ box.key))
        )


unusedBoxKey : List WorkTree.Box -> String -> String
unusedBoxKey boxes key =
    if List.any (\b -> b.key == key) boxes then
        unusedBoxKey boxes (key ++ "'")

    else
        key


messageBoxOf : String -> Model -> Maybe WorkTree.Box
messageBoxOf key model =
    List.head (List.filter (\b -> b.key == key) model.messageBoxes)


closeMessageBox : String -> Model -> Model
closeMessageBox key model =
    { model | messageBoxes = List.filter (\b -> b.key /= key) model.messageBoxes }


{-| The box of this key while it holds a message to send; blank text is none.
-}
sendableBox : String -> Model -> Maybe WorkTree.Box
sendableBox key model =
    messageBoxOf key model
        |> Maybe.andThen
            (\box ->
                if String.trim box.text == "" then
                    Nothing

                else
                    Just box
            )


{-| The writes that take storage from one model's two queues of changes to the
other's.
-}
queueWrites : Model -> Model -> List Encode.Value
queueWrites before after =
    Sync.writes before.sync after.sync ++ Priorities.writes before.priorities after.priorities


{-| Drops the Shift pressed in a box whose text the message changed, however it
did. A mark the message brought, as a restored page's, stays.
-}
unmarkChangedBoxes : Model -> Model -> Model
unmarkChangedBoxes before after =
    { after
        | shiftPressed =
            Set.filter
                (\box -> not (Set.member box before.shiftPressed) || boxText box before == boxText box after)
                after.shiftPressed
    }


{-| The text of this box; nothing for one never typed in or closed.
-}
boxText : String -> Model -> Maybe String
boxText box model =
    if box == reportBoxKey then
        Maybe.map .text model.reporter

    else if box == renameBoxKey then
        Maybe.map .text model.renameBox

    else
        case messageBoxOf box model of
            Just open ->
                Just open.text

            Nothing ->
                Dict.get box model.typed


{-| What Shift is remembered under for the report box, which has no card: an
answer field goes by its card's id, and no card has this one.
-}
reportBoxKey : String
reportBoxKey =
    "report"


{-| What Shift is remembered under for the rename box; no card has this id.
-}
renameBoxKey : String
renameBoxKey =
    "rename"


reportTextId : String
reportTextId =
    "report-text"


{-| How the page gets to a card: a glide when docket moves the owner, a jump
when the owner moves.
-}
type Motion
    = Glide
    | Jump


{-| The card the message has the page scroll to and how, told from the models
before and after it: the one moved to with a key, answered or set aside, or
reopened by an undo, or with a section just opened, the one a send moved on to,
and the focused one once the board an answer or such a send waited for is shown.
-}
cardToScroll : Msg -> Model -> Model -> Maybe ( String, Motion )
cardToScroll msg before after =
    let
        glided : Maybe String -> Maybe ( String, Motion )
        glided =
            Maybe.map (\card -> ( card, Glide ))

        -- Drawing a section the model holds open fires DetailToggled too, which
        -- opens nothing.
        withMoreOpen : String -> Maybe ( String, Motion )
        withMoreOpen card =
            if Set.size after.open > Set.size before.open then
                Just ( card, Jump )

            else
                Nothing

        movedOn : () -> Maybe ( String, Motion )
        movedOn () =
            changeOf before msg |> Maybe.andThen (\_ -> after.focused) |> glided

        movedBySend : () -> Maybe ( String, Motion )
        movedBySend () =
            if before.focused /= after.focused then
                glided after.focused

            else
                Nothing

        shownAfterAnswer : () -> Maybe ( String, Motion )
        shownAfterAnswer () =
            if before.scrollPending && not after.scrollPending then
                glided after.focused

            else
                Nothing
    in
    case msg of
        CardMoved card ->
            Just ( card, Jump )

        AnswerPressed _ _ ->
            movedOn ()

        OptionKeyed _ _ ->
            movedOn ()

        LaterPressed _ ->
            movedOn ()

        ParkKeyed _ ->
            movedOn ()

        TypedUsed _ ->
            movedOn ()

        TypedKeyed _ ->
            movedOn ()

        SendPressed _ ->
            movedBySend ()

        SendKeyed _ ->
            movedBySend ()

        UndoKeyed ->
            undoOf before |> Maybe.andThen Tuple.first |> glided

        DetailsKeyed card ->
            withMoreOpen card

        DetailToggled card _ _ ->
            withMoreOpen card

        OptionDetailsKeyed card option ->
            if Dict.get card after.optionDetails == Just option then
                Just ( card, Jump )

            else
                Nothing

        BoardLoaded _ _ ->
            shownAfterAnswer ()

        BoardChanged _ _ ->
            shownAfterAnswer ()

        _ ->
            Nothing


{-| The element ids of the sections of a card that the message opened, told from
the models before and after it, in the page's order: the details that it newly
opened, or the box of an option's details that it showed.
-}
openedSections : Msg -> Model -> Model -> List String
openedSections msg before after =
    let
        newDetails : String -> List String
        newDetails card =
            let
                opened : Set ( String, String )
                opened =
                    Set.diff after.open before.open
            in
            shownCard after card
                |> Maybe.map .details
                |> Maybe.withDefault []
                |> List.indexedMap Tuple.pair
                |> List.filter (\( _, detail ) -> Set.member ( card, detail.title ) opened)
                |> List.map (\( index, _ ) -> Piece.detailId card index)
    in
    case msg of
        DetailsKeyed card ->
            newDetails card

        DetailToggled card _ _ ->
            newDetails card

        OptionDetailsKeyed card option ->
            if Dict.get card after.optionDetails == Just option then
                [ Piece.optionDetailsId card ]

            else
                []

        _ ->
            []


{-| The id of the stack or Work line the message has the page scroll to and
how: the successor's stack, when the owner follows a replaced session's mark to
it, and a session's line, when the owner presses its name in the backlog.
-}
stackToScroll : Msg -> Maybe ( String, Motion )
stackToScroll msg =
    case msg of
        SuccessorPressed session ->
            Just ( "stack-" ++ session, Jump )

        WorkSessionPressed project session ->
            Just ( workLineId project session, Jump )

        _ ->
            Nothing


{-| The writes to the storage of what is not yet sent that the message causes.
-}
unsentWritesFor : Model -> Msg -> List Encode.Value
unsentWritesFor model msg =
    unsentWrites msg model (Tuple.first (update msg model))


unsentWrites : Msg -> Model -> Model -> List Encode.Value
unsentWrites msg before after =
    queueWrites before after
        ++ (case msg of
                -- The report's start state replaces the page's, which says
                -- nothing about what this browser has yet to send.
                ReportLoaded _ ->
                    []

                _ ->
                    Start.writes before.start after.start
           )


{-| A card key ends a press under way. A drag sends no mouseup, so the press
would otherwise hold folded a parked card that the keyboard moves to. It is
apart from `step`, whose own moves to a card must keep the press of a click.
-}
endPressOnKey : Msg -> Model -> Model
endPressOnKey msg model =
    case msg of
        CardMoved _ ->
            { model | pressed = Nothing }

        TypeKeyed _ ->
            { model | pressed = Nothing }

        OptionKeyed _ _ ->
            { model | pressed = Nothing }

        ParkKeyed _ ->
            { model | pressed = Nothing }

        TypedKeyed _ ->
            { model | pressed = Nothing }

        UndoKeyed ->
            { model | pressed = Nothing }

        _ ->
            model


{-| The history, newest first, as the page keeps it, given the board it held
before the newest message. Only a board load trims: one that draws a board with no
card drops everything before it (a stale reply draws none), and the 20th drops
what comes before the 10th-newest.
-}
trimmedHistory : Board -> List Msg -> List Msg
trimmedHistory held history =
    case history of
        newest :: _ ->
            if not (isBoardLoad newest) then
                history

            else if Maybe.map isEmptyBoard (boardDrawnBy newest (Just held)) == Just True then
                [ newest ]

            else if List.length (List.filter isBoardLoad history) < 20 then
                history

            else
                backToBoardLoad 10 history

        [] ->
            history


isBoardLoad : Msg -> Bool
isBoardLoad msg =
    case msg of
        BoardLoaded _ (Ok _) ->
            True

        BoardChanged _ _ ->
            True

        _ ->
            False


{-| The newest messages of a newest-first history, down to and including its
nth board load; all of them when it has fewer.
-}
backToBoardLoad : Int -> List Msg -> List Msg
backToBoardLoad n history =
    takeToBoardLoad n history []


takeToBoardLoad : Int -> List Msg -> List Msg -> List Msg
takeToBoardLoad n history taken =
    case history of
        msg :: older ->
            if not (isBoardLoad msg) then
                takeToBoardLoad n older (msg :: taken)

            else if n > 1 then
                takeToBoardLoad (n - 1) older (msg :: taken)

            else
                List.reverse (msg :: taken)

        [] ->
            List.reverse taken


{-| The message as the history keeps it: a report read from storage without its
page snapshot and files, which would otherwise end up in the next snapshot, and
a push subscription without its keys, which a report must not hold.
-}
recorded : Msg -> Msg
recorded msg =
    case msg of
        ReportRead id (Outbox.Found found) ->
            ReportRead id (Outbox.Found (namesOnly found.files))

        PushTurnedOn device ->
            PushTurnedOn (Push.withoutKeys device)

        PushTurnedOff device ->
            PushTurnedOff (Push.withoutKeys device)

        _ ->
            msg


namesOnly : List Outbox.Attachment -> { page : String, refPage : Maybe String, files : List Outbox.Attachment }
namesOnly files =
    { page = "", refPage = Nothing, files = List.map (\file -> { file | value = Encode.null }) files }


{-| Whether a message is a successful poll's, whose reply's arrival time is then
read; update reads the time for exactly these.
-}
asksReplyTime : Msg -> Bool
asksReplyTime msg =
    case msg of
        BoardLoaded _ (Ok _) ->
            True

        BoardChanged _ _ ->
            True

        BoardUnchanged ->
            True

        _ ->
            False


{-| The command with the writes to storage ahead of it; with none, the command
itself.
-}
storingFirst : List Encode.Value -> Cmd Msg -> Cmd Msg
storingFirst writes cmd =
    if List.isEmpty writes then
        cmd

    else
        Cmd.batch (List.map Ports.storeUnsent writes ++ [ cmd ])


{-| The model the message acts on: the owner's change to a page restored from a
report first discards the saved changes, so that cards show the board's state.
-}
discardRestored : Msg -> Model -> Model
discardRestored msg model =
    discardRestoredChanges msg (discardRestoredReports msg model)


{-| Filing, Put back or Discard on a page restored from a report first drops the
saved reports.
-}
discardRestoredReports : Msg -> Model -> Model
discardRestoredReports msg model =
    let
        discarded : () -> Model
        discarded () =
            { model | reports = Outbox.discardRestored model.reports }
    in
    case msg of
        ReportScrolled _ ->
            if hasReport model then
                discarded ()

            else
                model

        ReportPutBack _ ->
            discarded ()

        ReportDiscarded _ ->
            discarded ()

        _ ->
            model


discardRestoredChanges : Msg -> Model -> Model
discardRestoredChanges msg model =
    let
        discarded : () -> Model
        discarded () =
            markCards { model | sync = Sync.discardRestored model.sync }
    in
    case msg of
        PriorityChosen _ _ ->
            { model | priorities = Priorities.discardRestored model.priorities }

        AnswerPressed _ _ ->
            discarded ()

        OptionKeyed _ _ ->
            discarded ()

        LaterPressed _ ->
            discarded ()

        ParkKeyed _ ->
            discarded ()

        UndoKeyed ->
            discarded ()

        SchedulerPressed _ ->
            discarded ()

        PushTurnedOn _ ->
            discarded ()

        PushTurnedOff _ ->
            discarded ()

        SendPressed _ ->
            discarded ()

        MessageSubmitted key ->
            if sendableBox key model == Nothing then
                model

            else
                discarded ()

        MessagesDismissed _ ->
            discarded ()

        RenameSubmitted ->
            case submission model of
                Just (NewName _) ->
                    discarded ()

                _ ->
                    model

        EntryReadPressed _ ->
            discarded ()

        SendKeyed _ ->
            discarded ()

        ClosePressed _ ->
            discarded ()

        RemoveConfirmed _ ->
            discarded ()

        TypedUsed card ->
            if typedAnswer model card == Nothing then
                model

            else
                discarded ()

        TypedKeyed card ->
            if typedAnswer model card == Nothing then
                model

            else
                discarded ()

        _ ->
            model


{-| Draws up the marks of the model's queue over its board. A mark that did not
change stays the very same value, so that typing does not redraw its card.
-}
markCards : Model -> Model
markCards model =
    let
        keepHeld : String -> Sync.Mark -> Sync.Mark
        keepHeld id mark =
            case Dict.get id model.marks of
                Just held ->
                    if held == mark then
                        held

                    else
                        mark

                Nothing ->
                    mark
    in
    { model | marks = Dict.map keepHeld (Sync.marks (cardsOf model.board) model.sync) }


{-| The card as the page draws it, with the owner's changes laid over it.
-}
drawnCard : Model -> Card -> Card
drawnCard model card =
    Dict.get card.id model.marks
        |> Maybe.map .card
        |> Maybe.withDefault card


{-| The board as the page draws it, without the sessions shown as removed. One
whose removal was made under a former id stays, but does not count as idle
while that removal is pending or taken.
-}
drawnBoard : Model -> Board
drawnBoard model =
    let
        board : Board
        board =
            Sync.withNewNames model.sync model.board

        removals : List Sync.Removal
        removals =
            Sync.removals model.board model.sync

        unflagRemoved : Session -> Session
        unflagRemoved session =
            if List.any (\r -> r.refused == Nothing) (WorkTree.removalsOf board.running removals session.session) then
                { session | idleSince = Nothing }

            else
                session
    in
    { board
        | sessions =
            board.sessions
                |> List.filter (\s -> removalOf model s.session == Nothing)
                |> List.map (drawnSession model >> unflagRemoved)
    }


{-| The session with its cards as the page draws them. Its tab stays closable
while a close of it is not yet taken, also when docket has closed it and the
reply was lost, so that the Work line stays to say the close is not sent.
-}
drawnSession : Model -> Session -> Session
drawnSession model session =
    { session
        | cards = List.map (drawnCard model) session.cards
        , closable = session.closable || Sync.closeUnsent session.session model.sync
    }


{-| Polling and dragging traffic is left out of the history: a tick, an
unchanged board or a dragover (the browser repeats it all the while a drag
sits over the drop area) changes nothing a report needs to replay. A second of a retry wait is left
out too, and so are a failed read of the backlog and one that leaves the backlog
held as it is. The first answer is recorded even when it lists no project.
-}
isRecorded : Model -> Msg -> Bool
isRecorded model msg =
    case msg of
        Tick _ ->
            False

        BacklogTick _ ->
            False

        BacklogLoaded (Ok backlog) ->
            -- A read whose seq alone moved is kept only when it settles a change.
            Just ( backlog.projects, backlog.reportBeads )
                /= Maybe.map (\held -> ( held.projects, held.reportBeads )) model.backlog
                || Priorities.settles backlog.seq model.priorities

        BacklogLoaded (Err _) ->
            False

        BoardUnchanged ->
            False

        ReplyTimed _ ->
            False

        ReportDraggedOver ->
            False

        GlideMeasured _ _ ->
            False

        RetryTicked ->
            False

        ReloadPressed ->
            False

        VisibilityChanged _ ->
            False

        ConnectionTested _ _ ->
            False

        PageEventSeen _ ->
            False

        _ ->
            True


{-| Shows a tab's screen, which ends any typing; opening the screen already
shown changes nothing in the model. The shell hears of both, as a report's
address is not its screen's. With fromTop the screen is shown from its top and
not where it was left.
-}
openTab : { screen : String, fromTop : Bool } -> Msg -> Model -> ( Model, Cmd Msg )
openTab { screen, fromTop } msg model =
    let
        shown : Model
        shown =
            if screen == model.screen then
                model

            else
                { model | screen = screen, typing = Nothing, pressed = Nothing, beadHover = Nothing, choosing = Nothing }
    in
    ( shown, Cmd.batch [ Ports.showScreen { from = model.screen, to = screen, fromTop = fromTop }, commandsFor model msg ] )


{-| Notes the title request the page is about to make, when there is one.
-}
markTitleAsked : Model -> Model
markTitleAsked model =
    case titleToAsk model of
        Just ( id, _ ) ->
            { model
                | titleAwaited = Just id
                , beadsInFlight = Set.insert id model.beadsInFlight
                , beadsTried = Set.insert id model.beadsTried
            }

        Nothing ->
            model


{-| The bead id and project of the first source in page order whose title the
page has not asked for; none while a source's title is on its way.

Titles are asked one at a time because the server refuses more than four bead
requests at once. A title that failed is not asked for again when the board
changes.

-}
titleToAsk : Model -> Maybe ( String, String )
titleToAsk model =
    if model.titleAwaited /= Nothing then
        Nothing

    else
        shownSources model
            |> List.filter (\( source, _ ) -> isBeadId model.board.prefixes source && isUntried model source)
            |> List.head


isBeadId : List String -> String -> Bool
isBeadId prefixes source =
    Linkify.split "" prefixes source == [ Linkify.BeadId source ]


isUntried : Model -> String -> Bool
isUntried model id =
    not (Set.member id model.beadsTried || Dict.member id model.beadTitles)


answerFieldId : String -> String
answerFieldId card =
    "answer-" ++ card


{-| Typing carries on only when focus lands on the card being typed in.
-}
typingAfterFocus : String -> Maybe String -> Maybe String
typingAfterFocus card typing =
    if typing == Just card then
        typing

    else
        Nothing


{-| After an answer, focus moves to the card after the answered one, or to the
answered one when there is none after it.
-}
moveOn : String -> Model -> Model
moveOn card model =
    let
        moved : Model
        moved =
            focusCard (Maybe.withDefault card (cardAfter { model | focused = Just card } 1)) model
    in
    { moved | scrollPending = True }


{-| Sends a pick or a park, however it was made, and moves on from its card.
A click leaves the browser's focus on its button, which would pull focus back
or send again, so the card's buttons are blurred.
-}
sendAndMoveOn : Msg -> String -> Model -> ( Model, Cmd Msg )
sendAndMoveOn msg card model =
    let
        moved : Model
        moved =
            moveOn card model
    in
    ( { moved | sync = queuedBy model msg }, Cmd.batch [ commandsFor model msg, blurButtons card model ] )


{-| Sends the session's answered cards. When that changes the card the owner is
on, it ends any typing, blurs the buttons of the card moved from, as
sendAndMoveOn does, and has the scroll to the new card wait for a board shown
once the sent cards have left the page.
-}
sendStackAndMoveOn : Msg -> String -> Model -> ( Model, Cmd Msg )
sendStackAndMoveOn msg session model =
    let
        sent : Model
        sent =
            { model | sync = queuedBy model msg }

        active : Maybe String
        active =
            if cardsToSend model session == Nothing then
                model.focused

            else
                activeAfterSend (cardIdsOf session model.board)
                    (List.map (drawnCard model) (shownCardsInOrder model))
                    model.focused
    in
    if active == model.focused then
        ( sent, commandsFor model msg )

    else
        ( { sent | focused = active, typing = Nothing, scrollPending = True, scrollAwaitsSend = Just session }
        , Cmd.batch
            [ commandsFor model msg
            , model.focused
                |> Maybe.map (\card -> blurButtons card model)
                |> Maybe.withDefault Cmd.none
            ]
        )


{-| The card to be on after a send of the stack with these cards, given the
shown cards as drawn, in page order: the owner's card while it is open or in
another stack, else the first open card from the top of the sent stack on, going
on from the top of the page; none when no card is open.
-}
activeAfterSend : List String -> List Card -> Maybe String -> Maybe String
activeAfterSend stackCards shown focused =
    let
        isOpen : Card -> Bool
        isOpen card =
            card.status == Open

        isInStack : Card -> Bool
        isInStack card =
            List.member card.id stackCards

        isKept : Card -> Bool
        isKept card =
            Just card.id == focused && (isOpen card || not (isInStack card))

        fromSentStack : () -> List Card
        fromSentStack () =
            shown
                |> List.indexedMap Tuple.pair
                |> List.filter (Tuple.second >> isInStack)
                |> List.head
                |> Maybe.map (\( top, _ ) -> List.drop top shown)
                |> Maybe.withDefault shown
    in
    if List.any isKept shown then
        focused

    else
        (fromSentStack () ++ shown)
            |> List.filter isOpen
            |> List.head
            |> Maybe.map .id


cardIdsOf : String -> Board -> List String
cardIdsOf session board =
    cardsOf { board | sessions = List.filter (\s -> s.session == session) board.sessions }
        |> List.map .id


blurButtons : String -> Model -> Cmd Msg
blurButtons card model =
    shownCard model card
        |> Maybe.map Piece.buttonIds
        |> Maybe.withDefault []
        |> List.map (Dom.blur >> Task.attempt (\_ -> NoOp))
        |> Cmd.batch


{-| Leaves the page as it is when a pending Send has locked the card.
-}
unlessLocked : String -> (Model -> ( Model, Cmd Msg )) -> Model -> ( Model, Cmd Msg )
unlessLocked card act model =
    if isLocked model card then
        ( model, Cmd.none )

    else
        act model


isLocked : Model -> String -> Bool
isLocked model card =
    Dict.get card model.marks
        |> Maybe.map .locked
        |> Maybe.withDefault False


{-| Fills the card's box and puts the cursor in it.
-}
typeIn : String -> Model -> ( Model, Cmd Msg )
typeIn card model =
    ( fillBox card { model | focused = Just card, typing = Just card }
    , Task.attempt (\_ -> NoOp) (Dom.focus (answerFieldId card))
    )


{-| Puts the card's typed answer back in its box, to be edited. A box keeps any
text it holds, and a locked card's gets none.
-}
fillBox : String -> Model -> Model
fillBox card model =
    if typedIn model card /= "" || isLocked model card then
        model

    else
        case Maybe.map (drawnCard model >> answerOf) (shownCard model card) of
            Just (Piece.Typed answer) ->
                { model | typed = Dict.insert card answer model.typed }

            _ ->
                model


{-| Sends the typed answer and moves on, leaving the field. A blank field only
clears it.
-}
useTyped : Msg -> String -> Model -> ( Model, Cmd Msg )
useTyped msg card model =
    if String.trim (typedIn model card) == "" then
        ( { model | typed = Dict.remove card model.typed }, commandsFor model msg )

    else
        let
            ( moved, sendAndBlur ) =
                sendAndMoveOn msg card model
        in
        ( { moved | typed = Dict.remove card model.typed, typing = Nothing }
        , Cmd.batch [ sendAndBlur, Task.attempt (\_ -> NoOp) (Dom.blur (answerFieldId card)) ]
        )


{-| Stops a glide under way ahead of a move by a key or click, so that it does
not run on while the page is measured. The scroll a board brings does not: the
browser turns the glide to the new offset, and a stop would stutter it.
-}
stopBefore : Msg -> Cmd Msg
stopBefore msg =
    if isBoardLoad msg then
        Cmd.none

    else
        Ports.glide Nothing


{-| Scrolls the page for a move to a card: to what the message opened on it, when
it opened any section, and otherwise to the card.
-}
scrollToCard : Motion -> String -> List String -> Cmd Msg
scrollToCard motion card opened =
    if List.isEmpty opened then
        scrollIntoView motion card

    else
        jumpToOpened card opened


{-| Scrolls the page so the card is in view between the bar and the sync line,
and not at all if it already is. A glide's offset comes back as GlideMeasured, since a task
cannot call a port.
-}
scrollIntoView : Motion -> String -> Cmd Msg
scrollIntoView motion card =
    let
        id : String
        id =
            cardElementId card
    in
    case motion of
        Jump ->
            jumpTo id

        Glide ->
            offsetShowing id
                |> Task.attempt (Result.map (Tuple.second >> GlideMeasured card) >> Result.withDefault NoOp)


{-| Scrolls straight to where the element is in view between the bar and the
sync line, and not at all if it already is.
-}
jumpTo : String -> Cmd Msg
jumpTo id =
    jumpBy (offsetShowing id)


{-| Scrolls straight to where the card, or its opened sections when the card is
too tall for that, are in view between the bar and the sync line. The elements
are measured once the page has drawn the sections open.
-}
jumpToOpened : String -> List String -> Cmd Msg
jumpToOpened card sections =
    jumpBy
        (Task.map3
            (\space foundCard foundSections ->
                ( space.x
                , openedScrollTarget space.viewport
                    (liftedBy space.top foundCard.element)
                    (List.map (.element >> liftedBy space.top) foundSections)
                )
            )
            readingSpace
            (Dom.getElement (cardElementId card))
            (Task.sequence (List.map Dom.getElement sections))
        )


{-| Scrolls straight to the measured offset, and not at all when there is none.
-}
jumpBy : Task.Task Dom.Error ( Float, Maybe Float ) -> Cmd Msg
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
        |> Task.attempt (\_ -> NoOp)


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
        -- "selection-bar" is the id Piece.selectionButton gives the button's line.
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
    -- "reload-bar" is the id Piece.reloadBar gives the reload bar.
    Dom.getElement "reload-bar"
        |> Task.map (\bar -> syncRoom + bar.element.height)
        -- The only error is that no reload bar is drawn.
        |> Task.onError (\_ -> Task.succeed syncRoom)


{-| The room kept for the sync line at the bottom of the window, in pixels. It
must match the 142px in --sync-room in web/style.css, without the reload
bar's height.
-}
syncRoom : Float
syncRoom =
    142


{-| Scrolls a scrollable element so a child of it is in view, and not at all if
it already is. The page's own scroll is left alone.
-}
scrollIntoViewIn : String -> String -> Cmd Msg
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
        |> Task.attempt (\_ -> NoOp)


{-| The width of the scrolled panel's top border, in pixels. It must match the
top border of .file-panel in web/style.css.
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


{-| The scroll offset for a card with sections just opened, or Nothing when
what is to be shown is already inside the viewport: scrollTarget's for the card
when it fits the viewport, and otherwise for the block from the first opened
section's top to the last one's bottom. The sections are given in the page's
order.
-}
openedScrollTarget : { a | y : Float, height : Float } -> { b | y : Float, height : Float } -> List { b | y : Float, height : Float } -> Maybe Float
openedScrollTarget viewport card sections =
    if card.height <= viewport.height then
        scrollTarget viewport card

    else
        Maybe.map2
            (\first last -> scrollTarget viewport { y = first.y, height = last.y + last.height - first.y })
            (List.head sections)
            (List.head (List.reverse sections))
            |> Maybe.andThen identity


{-| The id of a card's element on the page.
-}
cardElementId : String -> String
cardElementId card =
    -- "card-" is the prefix Piece.card gives a card's id.
    "card-" ++ card


{-| Puts the board on the page, which ends the wait of a scroll pending on it,
unless the scroll waits for a send whose cards are still on the page. The marks
are brought up to the board before it is laid out, so that a card they no longer
hide takes its place in the same pass as the board's new cards, not after them.
-}
showBoard : Maybe String -> Board -> Model -> Model
showBoard tag board model =
    let
        sync : Sync.Queue
        sync =
            Sync.follow board.running (Sync.boardShown board model.sync)

        followed : Model
        followed =
            { model
                | messageBoxes = WorkTree.followBoxes board.running model.messageBoxes
                , places = WorkTree.places board model.places
            }
    in
    endScrollWait (dropGoneFocus board (layoutDrawn (markCards (noteHeldRefusals { followed | sync = sync, board = board, boardTag = tag, openWaiting = stillWaiting board model.openWaiting, openMessages = stillIdle board model.openMessages, removing = stillHeld model.board board model.removing }))))


{-| Ends the wait of a pending scroll, unless the send it waits for is still
pending and the page still draws one of its cards.
-}
endScrollWait : Model -> Model
endScrollWait model =
    if Maybe.map (isSendOnPage model) model.scrollAwaitsSend == Just True then
        model

    else
        { model | scrollPending = False, scrollAwaitsSend = Nothing }


{-| Whether the session's Send is pending and the page still draws one of its
cards, neither sent nor withdrawn.
-}
isSendOnPage : Model -> String -> Bool
isSendOnPage model session =
    let
        sending : List String
        sending =
            Maybe.withDefault [] (Sync.sending session model.sync)
    in
    cardsOf model.board
        |> List.any (\card -> List.member card.id sending && not (Board.isGone (drawnCard model card)))


{-| The project and session of each stack the queue shows as removed.
-}
removedStacks : Model -> List ( String, String )
removedStacks model =
    List.map (\removal -> ( removal.project, removal.session )) (stackRemovals model)


{-| The removals that have a line on the Threads tab: not one made on the Work
tab of a session without threads, as that had no stack.
-}
stackRemovals : Model -> List Sync.Removal
stackRemovals model =
    let
        hasThreads : String -> Bool
        hasThreads session =
            List.any (\s -> s.session == session && Board.hasThreads (drawnSession model s)) model.board.sessions
    in
    Sync.removals model.board model.sync
        |> List.filter (\removal -> not removal.onWork || hasThreads removal.session)


{-| The removal the page shows in the session's place, if it shows one.
-}
removalOf : Model -> String -> Maybe Sync.Removal
removalOf model session =
    Sync.removals model.board model.sync
        |> List.filter (\removal -> removal.session == session)
        |> List.head


{-| How the question about removing the session is asked now, on this drawn
board.
-}
howAsked : Board -> String -> Asked
howAsked board session =
    if List.any (\s -> s.session == session) (Board.idleSessions board) then
        UnderIdleMark

    else if WorkTree.offersRemove board session then
        UnderLanding

    else
        OnStack


{-| The question about removing a session, less one asked under a landing once
the process that held the session on the old board is gone, or the session has
ended since. What the new board alone tells is dropStaleQuestion's.
-}
stillHeld : Board -> Board -> Maybe Removing -> Maybe Removing
stillHeld old new removing =
    let
        runs : String -> Board -> Bool
        runs session board =
            List.any (\r -> r.session == session) board.running

        ended : String -> Board -> Bool
        ended session board =
            List.any (\s -> s.session == session && s.ended) board.sessions

        over : String -> Bool
        over session =
            (runs session old && not (runs session new))
                || (ended session new && not (ended session old))
    in
    case removing of
        Just question ->
            if question.asked == UnderLanding && over question.session then
                Nothing

            else
                removing

        Nothing ->
            Nothing


{-| Drops the question about removing a session once what it was asked under is
gone: the idle mark, the offer of Remove on the session's Work line, or the
stack.
-}
dropStaleQuestion : Model -> Model
dropStaleQuestion model =
    let
        stands : Removing -> Bool
        stands question =
            case question.asked of
                UnderIdleMark ->
                    howAsked (drawnBoard model) question.session == UnderIdleMark

                UnderLanding ->
                    howAsked (drawnBoard model) question.session /= OnStack

                OnStack ->
                    hasStack model question.session
    in
    case model.removing of
        Just question ->
            if stands question then
                model

            else
                { model | removing = Nothing }

        Nothing ->
            model


{-| Takes the owner's attention off a card of the session; what is typed stays.
-}
leaveSession : String -> Model -> Model
leaveSession session model =
    let
        isTheirs : String -> Bool
        isTheirs id =
            model.board.sessions
                |> List.filter (\s -> s.session == session)
                |> List.concatMap .cards
                |> List.any (\c -> c.id == id)
    in
    if Maybe.map isTheirs model.focused == Just True then
        { model | focused = Nothing, typing = Nothing }

    else
        model


{-| Clears focus and typing when the changes remove the focused card's session,
which opens the dialog for a card typed in, as a whole board without it does.
-}
dropRemovedFocus : Board -> Model -> Model
dropRemovedFocus changes model =
    let
        left : Model
        left =
            changes.sessions
                |> List.filter .removed
                |> List.foldl (\s -> leaveSession s.session) model
    in
    if left.typing == model.typing then
        left

    else
        { left | lost = lostThread False model }


{-| The sessions with an open message that the board shows still waiting, so
that the message of a later wait starts folded.
-}
stillWaiting : Board -> Set String -> Set String
stillWaiting board openWaiting =
    board.sessions
        |> List.filter (\session -> session.waiting /= Nothing)
        |> List.map .session
        |> Set.fromList
        |> Set.intersect openWaiting


{-| The open messages of the sessions that the board shows still idle, so that
the messages of a later idle time start folded. An open first prompt stays
whatever the session does; `forgetFirstPrompts` drops it.
-}
stillIdle : Board -> Set ( String, String ) -> Set ( String, String )
stillIdle board openMessages =
    let
        idle : List String
        idle =
            board.sessions
                |> List.filter (\session -> session.idleSince /= Nothing)
                |> List.map .session
    in
    Set.filter (\( session, part ) -> part == "first-prompt" || List.member session idle) openMessages


{-| Drops the open first prompt of a session the page draws no stack for, so
that it is folded when the stack comes back.
-}
forgetFirstPrompts : Model -> Model
forgetFirstPrompts model =
    { model | openMessages = Set.filter (\( session, part ) -> part /= "first-prompt" || hasStack model session) model.openMessages }


{-| Places the refusals of stored changes on the board the page holds, and says
in the page notice why those it does not show were not applied.
-}
noteHeldRefusals : Model -> Model
noteHeldRefusals model =
    let
        ( queue, gone ) =
            Sync.placeRefusals model.board model.sync

        add : String -> Maybe String -> Maybe String
        add why notice =
            Just (Maybe.withDefault "" (Maybe.map (\said -> said ++ " · ") notice) ++ "Not applied: " ++ why)
    in
    { model | sync = queue, notice = List.foldl add model.notice gone }


{-| Both replies carried a tag, and the tags are not the same.
-}
tagsDiffer : Maybe String -> Maybe String -> Bool
tagsDiffer held new =
    Maybe.map2 (/=) held new == Just True


step : Msg -> Model -> ( Model, Cmd Msg )
step msg model =
    case msg of
        BoardLoaded _ (Ok _) ->
            takeBoardAndAsk msg model

        BoardLoaded _ (Err _) ->
            takeReplyAndAsk msg model

        BoardChanged _ _ ->
            takeBoardAndAsk msg model

        BoardUnchanged ->
            ( { model | connection = Connection.success model.connection }, Cmd.none )

        ReplyTimed time ->
            ( { model | connection = Connection.replyTimed time model.connection }, Cmd.none )

        BacklogLoaded (Ok backlog) ->
            ( takeBacklog backlog model, Ports.screenRead "backlog" )

        BacklogLoaded (Err _) ->
            -- The backlog last shown stays, and the next tick reads again.
            ( model, Cmd.none )

        BeadFocused bead ->
            ( { model | focusedBead = Just bead }, Cmd.none )

        BeadMoved bead ->
            ( { model | focusedBead = Just bead }, jumpTo (beadRowId bead) )

        ChoicesOpened bead ->
            ( { model | choosing = Just bead }, Cmd.none )

        ChoicesClosed ->
            ( { model | choosing = Nothing }, Cmd.none )

        PriorityChosen _ _ ->
            ( { model | priorities = Tuple.first (priorityChange model msg), choosing = Nothing }, commandsFor model msg )

        TabOpened screen ->
            openTab { screen = screen, fromTop = False } msg model

        WorkSessionPressed project _ ->
            -- From the top: a line that has gone by the time of the press then
            -- leaves Work at its top, not where it was left.
            openTab { screen = "work", fromTop = True } msg { model | foldedProjects = Set.remove project model.foldedProjects }

        ClockRead offset ->
            ( { model | connection = Connection.clockRead offset model.connection }, Cmd.none )

        ReportDraggedOver ->
            ( model, Cmd.none )

        -- update unwraps it before it gets here.
        PageServed _ reply ->
            step reply model

        ReloadPressed ->
            ( model, Browser.Navigation.reload )

        CardFocused card ->
            ( focusCard card model, Cmd.none )

        PressStarted ->
            ( { model | pressed = recordPress model }, Cmd.none )

        PressEnded ->
            ( { model | pressed = Nothing }, Cmd.none )

        CardMoved card ->
            ( focusCard card model, Cmd.none )

        GlideMeasured card offset ->
            ( model
            , if model.screen == "board" && model.focused == Just card then
                Ports.glide offset

              else
                Cmd.none
            )

        AnswerPressed card _ ->
            unlessLocked card (sendAndMoveOn msg card) model

        OptionKeyed card _ ->
            unlessLocked card (sendAndMoveOn msg card) model

        LaterPressed card ->
            unlessLocked card (sendAndMoveOn msg card) model

        ParkKeyed card ->
            unlessLocked card (sendAndMoveOn msg card) model

        UndoKeyed ->
            case undoOf model of
                Just ( card, ( queue, _ ) ) ->
                    let
                        moved : Model
                        moved =
                            card
                                |> Maybe.map (\id -> focusCard id model)
                                |> Maybe.withDefault model
                    in
                    ( { moved | sync = queue }, commandsFor model msg )

                Nothing ->
                    ( model, Cmd.none )

        ChangeReplied id reply ->
            case Start.reply id reply model.start of
                Just start ->
                    ( { model
                        | start = start
                        , ticked = untickStarted (Start.confirmed id reply model.start) model
                      }
                    , commandsFor model msg
                    )

                Nothing ->
                    takeChangeReply id reply model

        StartOpened ->
            let
                opened : Start.State
                opened =
                    Start.open model.start
            in
            ( { model | start = opened }, Cmd.batch [ commandsFor model msg, focusStartForm opened ] )

        StartClosed ->
            ( { model | start = Start.close model.start }, Cmd.none )

        ProjectsLoaded projects ->
            ( { model | start = Start.listed projects model.start }, focusFirstListed model.start )

        StartProjectPicked project ->
            ( { model | start = Start.pickProject project model.start }, Cmd.none )

        StartModePicked mode ->
            ( { model | start = Start.pickMode mode model.start }, Cmd.none )

        StartPromptTyped prompt ->
            ( { model | start = Start.typePrompt prompt model.start }, Cmd.none )

        StartSubmitted ->
            ( { model | start = Tuple.first (Start.submit model.page model.start) }, commandsFor model msg )

        BeadTicked bead ->
            ( { model | ticked = toggled bead model.ticked }, Cmd.none )

        SelectionStartPressed ->
            case selectionOf model of
                Just selection ->
                    let
                        opened : Start.State
                        opened =
                            Start.openOn selection model.start
                    in
                    ( { model | start = opened }, Cmd.batch [ commandsFor model msg, focusStartForm opened ] )

                Nothing ->
                    ( model, Cmd.none )

        RetryTicked ->
            let
                ( ticked, reportCmd ) =
                    applyReportChange msg model
            in
            ( { ticked | sync = queuedBy model msg, priorities = Tuple.first (priorityChange model msg), start = Tuple.first (Start.tick model.start) }, Cmd.batch [ commandsFor model msg, reportCmd ] )

        SendPressed session ->
            sendStackAndMoveOn msg session model

        SendKeyed session ->
            sendStackAndMoveOn msg session model

        ClosePressed _ ->
            ( { model | sync = queuedBy model msg }, commandsFor model msg )

        SchedulerPressed _ ->
            ( { model | sync = queuedBy model msg }, commandsFor model msg )

        SuccessorPressed _ ->
            ( model, Cmd.none )

        MessagePressed session project ->
            openMessageBox session project model

        MessageTyped key typed ->
            ( { model
                | messageBoxes =
                    List.map
                        (\b ->
                            if b.key == key then
                                { b | text = typed }

                            else
                                b
                        )
                        model.messageBoxes
              }
            , Cmd.none
            )

        MessageSubmitted key ->
            case sendableBox key model of
                Just _ ->
                    ( closeMessageBox key { model | sync = queuedBy model msg }, commandsFor model msg )

                Nothing ->
                    ( model, Cmd.none )

        MessageCancelled key ->
            ( closeMessageBox key model, Cmd.none )

        MessagesDismissed _ ->
            ( { model | sync = queuedBy model msg }, commandsFor model msg )

        RenamePressed session project ->
            ( { model | renameBox = Just { session = session, project = project, text = shownName model { session = session, project = project } } }
            , Ports.selectFocus "rename-box-field"
            )

        RenameTyped typedName ->
            ( { model | renameBox = Maybe.map (\box -> { box | text = typedName }) model.renameBox }, Cmd.none )

        RenameSubmitted ->
            if submission model == Just TooLong then
                ( model, Cmd.none )

            else
                ( { model | renameBox = Nothing, sync = queuedBy model msg }, commandsFor model msg )

        RenameCancelled ->
            ( { model | renameBox = Nothing }, Cmd.none )

        EntryReadPressed _ ->
            ( { model | sync = queuedBy model msg }, commandsFor model msg )

        RefusedMessageDismissed change ->
            ( { model | sync = Sync.dropRefusedMessage change model.sync }, Cmd.none )

        RemovePressed session ->
            ( { model | removing = Just { session = session, asked = howAsked (drawnBoard model) session } }, Cmd.none )

        RemoveDeclined ->
            ( { model | removing = Nothing }, Cmd.none )

        RemoveConfirmed session ->
            let
                left : Model
                left =
                    leaveSession session model
            in
            ( { left | sync = queuedBy model msg, removing = Nothing }, commandsFor model msg )

        DetailsKeyed card ->
            let
                keys : List ( String, String )
                keys =
                    shownCard model card
                        |> Maybe.map (.details >> List.map (\d -> ( card, d.title )))
                        |> Maybe.withDefault []
            in
            if List.all (\key -> Set.member key model.open) keys then
                ( { model | open = List.foldl Set.remove model.open keys }, Cmd.none )

            else
                ( { model | open = List.foldl Set.insert model.open keys }, Cmd.none )

        OptionDetailsKeyed card option ->
            if Dict.get card model.optionDetails == Just option then
                ( { model | optionDetails = Dict.remove card model.optionDetails }, Cmd.none )

            else
                ( { model | optionDetails = Dict.insert card option model.optionDetails }, Cmd.none )

        TypeKeyed card ->
            unlessLocked card (typeIn card) model

        ChipPressed card ->
            unlessLocked card (typeIn card) model

        TypingLeft card ->
            ( { model | typing = Nothing }
            , Task.attempt (\_ -> NoOp) (Dom.blur (answerFieldId card))
            )

        FieldFocused card ->
            let
                inField : Model
                inField =
                    { model | focused = Just card, typing = Just card }
            in
            -- An emptied box stays empty, as coming back to the window gives it
            -- the cursor too.
            if Dict.get card model.typed == Just "" then
                ( inField, Cmd.none )

            else
                ( fillBox card inField, Cmd.none )

        FieldBlurred card ->
            if model.typing == Just card then
                ( { model | typing = Nothing }, Cmd.none )

            else
                ( model, Cmd.none )

        ShiftPressed box ->
            ( { model | shiftHeld = Set.insert box model.shiftHeld, shiftPressed = Set.insert box model.shiftPressed }, Cmd.none )

        ShiftReleased box ->
            ( { model | shiftHeld = Set.remove box model.shiftHeld }, Cmd.none )

        DetailToggled card title isOpen ->
            if isOpen then
                ( { model | open = Set.insert ( card, title ) model.open }, Cmd.none )

            else
                ( { model | open = Set.remove ( card, title ) model.open }, Cmd.none )

        BriefingToggled session source isOpen ->
            if isOpen then
                ( { model | openBriefings = Set.insert ( session, source ) model.openBriefings }, Cmd.none )

            else
                ( { model | openBriefings = Set.remove ( session, source ) model.openBriefings }, Cmd.none )

        WaitingToggled session isOpen ->
            if isOpen then
                ( { model | openWaiting = Set.insert session model.openWaiting }, Cmd.none )

            else
                ( { model | openWaiting = Set.remove session model.openWaiting }, Cmd.none )

        LastMessageToggled session part isOpen ->
            if isOpen then
                ( { model | openMessages = Set.insert ( session, part ) model.openMessages }, Cmd.none )

            else
                ( { model | openMessages = Set.remove ( session, part ) model.openMessages }, Cmd.none )

        ProjectToggled project ->
            if Set.member project model.foldedProjects then
                ( { model | foldedProjects = Set.remove project model.foldedProjects }, Cmd.none )

            else
                ( { model | foldedProjects = Set.insert project model.foldedProjects }, Cmd.none )

        BacklogProjectToggled folder ->
            ( toggleBacklogFold folder model, Cmd.none )

        BacklogLabelsTyped words ->
            ( dropUnlisted { model | backlogLabels = words }, Cmd.none )

        UnitToggled project unit ->
            if Set.member ( project, unit ) model.openUnits then
                ( { model | openUnits = Set.remove ( project, unit ) model.openUnits }, Cmd.none )

            else
                ( { model | openUnits = Set.insert ( project, unit ) model.openUnits }, Cmd.none )

        TypedChanged card text ->
            ( { model | typed = Dict.insert card text model.typed }, Cmd.none )

        TypedUsed card ->
            unlessLocked card (useTyped msg card) model

        TypedKeyed card ->
            unlessLocked card (useTyped msg card) model

        ReportOpened ->
            ( { model | notice = Nothing, reporter = Just (Maybe.withDefault emptyReporter model.reporter) }
            , focusReportText
            )

        ReportClosed ->
            ( { model | reporter = Nothing }, Cmd.none )

        KeyListToggled ->
            ( { model | keyList = not model.keyList }, Cmd.none )

        KeyListClosed ->
            ( { model | keyList = False }, Cmd.none )

        ReportListToggled ->
            ( { model | reportList = not model.reportList }, Cmd.none )

        ReportListClosed ->
            ( { model | reportList = False }, Cmd.none )

        LostThreadEscapable card ->
            ( { model
                | lost =
                    Maybe.map
                        (\lost -> { lost | escapable = lost.escapable || lost.card == card })
                        model.lost
              }
            , Cmd.none
            )

        LostThreadClosed ->
            ( { model | lost = Nothing }, Cmd.none )

        EscapePressed ->
            if model.choosing /= Nothing then
                ( { model | choosing = Nothing }, Cmd.none )

            else if model.keyList then
                ( { model | keyList = False }, Cmd.none )

            else if model.bead /= Nothing then
                ( { model | bead = Nothing }, Cmd.none )

            else if model.start.shown then
                ( { model | start = Start.close model.start }, Cmd.none )

            else if model.reporter /= Nothing then
                ( { model | reporter = Nothing }, Cmd.none )

            else if model.file /= Nothing then
                ( { model | file = Nothing }, Cmd.none )

            else if model.removing /= Nothing then
                ( { model | removing = Nothing }, Cmd.none )

            else
                ( { model | reportList = False }, Cmd.none )

        BeadOpened id _ ->
            ( { model | bead = Just { id = id, content = Piece.BeadLoading }, file = Nothing }, commandsFor model msg )

        BeadLoaded id result ->
            ( { model | bead = Maybe.map (withBeadResult id result) model.bead }, Cmd.none )

        EarlierPressed card _ ->
            if Dict.member card model.earlier then
                ( { model | earlier = Dict.remove card model.earlier }, Cmd.none )

            else
                ( { model | earlier = Dict.insert card Piece.EarlierLoading model.earlier }, commandsFor model msg )

        EarlierLoaded card result ->
            ( { model | earlier = withEarlierResult card result model.earlier }, Cmd.none )

        BeadHovered id _ anchor ->
            let
                asking : Bool
                asking =
                    not (List.isEmpty (requestsFor model msg))
            in
            ( { model
                | beadHover = Just { id = id, anchor = anchor, error = Nothing }
                , beadsInFlight =
                    if asking then
                        Set.insert id model.beadsInFlight

                    else
                        model.beadsInFlight
                , beadsTried =
                    if asking then
                        Set.insert id model.beadsTried

                    else
                        model.beadsTried
              }
            , commandsFor model msg
            )

        BeadHoverEnded ->
            ( { model | beadHover = Nothing }, Cmd.none )

        BeadTitled _ _ ->
            takeReplyAndAsk msg model

        BeadClosed ->
            ( { model | bead = Nothing }, Cmd.none )

        FileOpened session path line ->
            ( { model | file = Just { session = session, path = path, content = Piece.FileLoading, line = line }, bead = Nothing }, commandsFor model msg )

        FileLoaded session path result ->
            ( { model | file = Maybe.map (withFileResult session path result) model.file }
            , scrollToFileLine session path result model.file
            )

        FileClosed ->
            ( { model | file = Nothing }, Cmd.none )

        ReportTyped typed ->
            ( withReporter (\r -> { r | text = typed }) model, Cmd.none )

        ReportFilesPicked files ->
            ( withReporter (\r -> { r | files = files }) model, Cmd.none )

        ReportSubmitted ->
            if hasReport model then
                ( model
                , Dom.getViewport
                    |> Task.perform (\v -> ReportScrolled { x = v.viewport.x, y = v.viewport.y })
                )

            else
                ( model, Cmd.none )

        ReportScrolled _ ->
            applyReportChange msg model

        ReportReplied _ _ ->
            applyReportChange msg model

        ReportsListed _ ->
            applyReportChange msg model

        ReportRead _ _ ->
            applyReportChange msg model

        ReportPutBack _ ->
            applyReportChange msg model

        ReportDiscarded _ ->
            applyReportChange msg model

        NotifyPressed ->
            ( model, pushFor model msg |> Maybe.map Ports.push |> Maybe.withDefault Cmd.none )

        PushFound found ->
            ( { model | push = found }, Cmd.none )

        PushTurnedOn device ->
            ( { model | sync = queuedBy model msg, push = Maybe.map (\push -> { push | endpoint = Just device.endpoint }) model.push }, commandsFor model msg )

        PushTurnedOff _ ->
            ( { model | sync = queuedBy model msg, push = Maybe.map (\push -> { push | endpoint = Nothing }) model.push }, commandsFor model msg )

        ReportLoaded (Ok report) ->
            ( closeReporter (restoreReport report { model | restoring = Nothing })
            , Task.perform (\_ -> NoOp) (Dom.setViewport report.scroll.x report.scroll.y)
            )

        ReportLoaded (Err error) ->
            let
                loaded : Model
                loaded =
                    { model | restoring = Nothing, notice = Just error }
            in
            ( loaded, commandsFor loaded Started )

        _ ->
            ( model, commandsFor model msg )


{-| Folds or unfolds the backlog's project in the folder. Folding it takes the
focus and the open choices from its beads; its ticks stay.
-}
toggleBacklogFold : String -> Model -> Model
toggleBacklogFold folder model =
    if Set.member folder model.foldedBacklogProjects then
        { model | foldedBacklogProjects = Set.remove folder model.foldedBacklogProjects }

    else
        { model
            | foldedBacklogProjects = Set.insert folder model.foldedBacklogProjects
            , focusedBead = beadOutside folder model.focusedBead
            , choosing = beadOutside folder model.choosing
        }


{-| The bead, unless it is of the project in the folder.
-}
beadOutside : String -> Maybe Backlog.Ref -> Maybe Backlog.Ref
beadOutside folder =
    Maybe.andThen
        (\bead ->
            if bead.project == folder then
                Nothing

            else
                Just bead
        )


toggled : Backlog.Ref -> List Backlog.Ref -> List Backlog.Ref
toggled bead ticked =
    if List.member bead ticked then
        List.filter ((/=) bead) ticked

    else
        bead :: ticked


{-| Puts the ticks in the order the backlog shows them, drops those it no longer
lists, and gives a start form on beads the ones left.
-}
followTicks : Model -> Model
followTicks model =
    if List.isEmpty model.ticked && model.start.beads == Nothing then
        model

    else
        let
            followed : Model
            followed =
                { model | ticked = stillListed (drawnProjects model) model.ticked }
        in
        { followed | start = Start.follow (selectionOf followed) followed.start }


{-| The ticked beads the projects list, in their order. A project that could not
be read keeps its ticks as they were. No tick holds an id that may not be sent.
-}
stillListed : List Backlog.Project -> List Backlog.Ref -> List Backlog.Ref
stillListed projects ticked =
    List.concatMap
        (\project ->
            if project.error /= Nothing then
                List.filter (.project >> (==) project.project) ticked

            else
                Backlog.inOrder project.beads
                    |> List.map (\item -> { project = project.project, id = item.id })
                    |> List.filter (\bead -> List.member bead ticked)
        )
        projects
        |> List.filter (.id >> Start.canSend)


{-| What a start on the ticked beads is on; Nothing with none ticked or when
their project takes no start. The ticks are of one project.
-}
selectionOf : Model -> Maybe Start.Selection
selectionOf model =
    projectsOf model.backlog
        |> List.filter (\project -> List.any (.project >> (==) project.project) model.ticked)
        |> List.filterMap .startAs
        |> List.head
        |> Maybe.map (\name -> { project = name, beads = List.map .id model.ticked })


{-| The ticks left once docket confirmed this start: those it did not send.
-}
untickStarted : Maybe Start.Pending -> Model -> List Backlog.Ref
untickStarted confirmed model =
    case confirmed of
        Just start ->
            let
                paths : List String
                paths =
                    projectsOf model.backlog
                        |> List.filter (.startAs >> (==) (Just start.project))
                        |> List.map .project

                sent : Backlog.Ref -> Bool
                sent bead =
                    List.member bead.project paths && List.member bead.id (Maybe.withDefault [] start.beads)
            in
            List.filter (not << sent) model.ticked

        Nothing ->
            model.ticked


{-| Puts a read of the backlog on the page.
-}
takeBacklog : Backlog -> Model -> Model
takeBacklog backlog model =
    dropUnlisted { model | backlog = Just backlog, priorities = Priorities.read backlog.seq model.priorities }


{-| Takes the focus and the open choices from a bead the backlog no longer lists.
-}
dropUnlisted : Model -> Model
dropUnlisted model =
    let
        keptIfListed : Maybe Backlog.Ref -> Maybe Backlog.Ref
        keptIfListed bead =
            if Maybe.map (isListed model) bead == Just True then
                bead

            else
                Nothing
    in
    { model | focusedBead = keptIfListed model.focusedBead, choosing = keptIfListed model.choosing }


{-| The queue of priorities after the message, and the change to send now, if any.
-}
priorityChange : Model -> Msg -> ( Priorities.Queue, Maybe Priorities.Change )
priorityChange model msg =
    let
        unchanged : ( Priorities.Queue, Maybe Priorities.Change )
        unchanged =
            ( model.priorities, Nothing )
    in
    case msg of
        PriorityChosen bead priority ->
            let
                shown : Maybe Int
                shown =
                    priorityOf model bead
            in
            if shown == Nothing || shown == Just priority then
                unchanged

            else
                Priorities.choose model.page bead priority model.priorities

        ChangeReplied id reply ->
            Priorities.reply id reply (Maybe.withDefault 0 (Maybe.map .seq model.backlog)) model.priorities
                |> Maybe.withDefault unchanged

        RetryTicked ->
            Priorities.tick model.priorities

        _ ->
            unchanged


priorityRequests : Model -> Msg -> List Api.Request
priorityRequests model msg =
    Tuple.second (priorityChange (discardRestored msg model) msg)
        |> Maybe.map (priorityRequest model.page >> List.singleton)
        |> Maybe.withDefault []


{-| The request that makes one attempt at the priority change.
-}
priorityRequest : String -> Priorities.Change -> Api.Request
priorityRequest page change =
    Api.priorityRequest page change.id { project = change.project, id = change.bead } change.priority


beadRowId : Backlog.Ref -> String
beadRowId bead =
    "bead-" ++ bead.project ++ "-" ++ bead.id


{-| Takes docket's answer to a change of the queue.
-}
takeChangeReply : String -> Sync.Reply -> Model -> ( Model, Cmd Msg )
takeChangeReply id reply model =
    case Sync.reply id reply model.board model.sync of
        Just ( queue, replied, _ ) ->
            let
                answered : Model
                answered =
                    keepRefusedTyping reply replied { model | sync = queue }
            in
            -- Before the first board nothing says what is on it.
            ( if model.board.seq > 0 then
                noteHeldRefusals answered

              else
                answered
            , commandsFor model (ChangeReplied id reply)
            )

        Nothing ->
            ( { model | priorities = Tuple.first (priorityChange model (ChangeReplied id reply)) }, commandsFor model (ChangeReplied id reply) )


{-| The model with the owner's attention on that card.
-}
focusCard : String -> Model -> Model
focusCard card model =
    { model | focused = Just card, typing = typingAfterFocus card model.typing }


{-| Takes in a reply that carries the board, and tells the shell the board has
been read.
-}
takeBoardAndAsk : Msg -> Model -> ( Model, Cmd Msg )
takeBoardAndAsk msg model =
    let
        ( taken, cmd ) =
            takeReplyAndAsk msg model
    in
    ( taken, Cmd.batch [ cmd, Ports.screenRead "board" ] )


{-| Takes in a board or title reply, and asks for the next source's title.
-}
takeReplyAndAsk : Msg -> Model -> ( Model, Cmd Msg )
takeReplyAndAsk msg model =
    let
        taken : Model
        taken =
            takeReply msg model

        -- The answer is for the bead asked about next, not for one the message
        -- names.
        asks : List (Cmd Msg)
        asks =
            titleToAsk taken
                |> Maybe.map (\( id, _ ) -> List.map (sendExpecting (expectTitle id)) (requestsFor model msg))
                |> Maybe.withDefault []

        waits : List (Cmd Msg)
        waits =
            case ( model.lost, taken.lost ) of
                ( Nothing, Just lost ) ->
                    [ Process.sleep escapeIgnoredFor |> Task.perform (\() -> LostThreadEscapable lost.card) ]

                _ ->
                    []
    in
    -- One flat batch: with nothing to send it equals Cmd.none, which a batch
    -- holding commandsFor's batch would not.
    ( markTitleAsked taken, Cmd.batch (asks ++ waits) )


{-| What a board or title reply changes. It makes no request: the title to ask
for is read from its result.
-}
takeReply : Msg -> Model -> Model
takeReply msg model =
    case msg of
        BoardLoaded tag (Ok board) ->
            let
                otherLog : Bool
                otherLog =
                    board.seq < model.board.seq || (board.seq == model.board.seq && tagsDiffer model.boardTag tag)

                held : Model
                held =
                    { model
                        | boardArrived = True
                        , sync =
                            if otherLog then
                                Sync.forgetLog model.sync

                            else
                                Sync.dropLanded model.sync
                        , connection = Connection.success model.connection
                    }
            in
            -- A whole board at the page's seq can still be another log's, which
            -- its tag shows.
            if board.seq == model.board.seq && board.home == model.board.home && board.units == model.board.units && board.running == model.board.running && board.prefixes == model.board.prefixes && board.notifications == model.board.notifications && board.schedulerOn == model.board.schedulerOn && board.schedulerRuns == model.board.schedulerRuns && board.feed == model.board.feed && board.reports == model.board.reports && not (tagsDiffer model.boardTag tag) then
                noteHeldRefusals { held | boardTag = tag }

            else
                showBoard tag board (dropMissingFocus board { held | boardRestored = False })

        BoardLoaded _ (Err error) ->
            { model | connection = Connection.failure error model.connection }

        BoardChanged tag changes ->
            let
                replied : Model
                replied =
                    { model | connection = Connection.success model.connection }
            in
            if isStale changes model.board then
                replied

            else
                showBoard tag (Board.merge changes model.board) (dropRemovedFocus changes replied)

        BeadTitled id result ->
            keepBeadTitle id result (endTitleRequest id model)

        _ ->
            model


{-| Notes that the bead's title request has had its reply.
-}
endTitleRequest : String -> Model -> Model
endTitleRequest id model =
    { model
        | beadsInFlight = Set.remove id model.beadsInFlight
        , titleAwaited =
            if model.titleAwaited == Just id then
                Nothing

            else
                model.titleAwaited
    }


{-| What a message does to the queue of reports: the model after it, the
operations on the stored reports, the upload to make with its files, and whether
the report box takes the cursor.
-}
type alias ReportChange =
    { model : Model
    , store : List Encode.Value
    , upload : Maybe { id : String, request : Api.Upload, files : List Outbox.Attachment }
    , focus : Bool
    }


reportChangeOf : Msg -> Model -> ReportChange
reportChangeOf msg model =
    let
        unchanged : ReportChange
        unchanged =
            { model = model, store = [], upload = Nothing, focus = False }

        queued : ( Outbox.Queue, List Encode.Value ) -> ReportChange
        queued ( reports, store ) =
            { unchanged | model = { model | reports = reports }, store = store }
    in
    case msg of
        ReportScrolled scroll ->
            case model.reporter of
                Just reporter ->
                    if hasReport model then
                        fileReport scroll reporter model

                    else
                        unchanged

                Nothing ->
                    unchanged

        ReportReplied id reply ->
            let
                ( reports, store ) =
                    Outbox.reply id reply model.reports

                notice : Maybe String
                notice =
                    case reply of
                        Outbox.Filed filed ->
                            Just ("Filed " ++ filed)

                        _ ->
                            model.notice
            in
            { unchanged | model = { model | reports = reports, notice = notice }, store = store }

        ReportsListed stored ->
            queued (Outbox.listed stored model.reports)

        ReportRead id record ->
            readReport id record model

        ReportPutBack id ->
            if boxHolds model then
                unchanged

            else
                { unchanged | store = Outbox.putBack id model.reports }

        ReportDiscarded id ->
            queued (Outbox.discard id model.reports)

        RetryTicked ->
            queued (Outbox.tick model.reports)

        _ ->
            unchanged


{-| Queues what the box holds, with the page as it is, and empties the box.
-}
fileReport : Scroll -> Reporter -> Model -> ReportChange
fileReport scroll reporter model =
    let
        kept : List Msg
        kept =
            reportMessages model

        ( reports, store ) =
            Outbox.file model.page
                { text = reporter.text
                , files = reporter.files
                , page = Encode.encode 0 (wholePage kept model scroll)
                , refPage = Encode.encode 0 (referencePage kept model scroll)
                }
                model.reports
    in
    { model = { model | reports = reports, reporter = Just emptyReporter }
    , store = store
    , upload = Nothing
    , focus = True
    }


readReport : String -> Outbox.Record -> Model -> ReportChange
readReport id record model =
    let
        ( reports, store, result ) =
            Outbox.read id record (not (boxHolds model)) model.reports

        queued : ReportChange
        queued =
            { model = { model | reports = reports }, store = store, upload = Nothing, focus = False }
    in
    case result of
        Outbox.Upload report ->
            { queued
                | upload =
                    Just
                        { id = id
                        , request = Api.reportUpload model.page id { text = report.text, page = report.page, files = List.map .name report.files }
                        , files = report.files
                        }
            }

        Outbox.PutBack report ->
            { queued | model = { model | reports = reports, reporter = Just report }, focus = True }

        Outbox.Unused ->
            queued


applyReportChange : Msg -> Model -> ( Model, Cmd Msg )
applyReportChange msg model =
    let
        change : ReportChange
        change =
            reportChangeOf msg model
    in
    ( change.model
    , Cmd.batch
        [ storeReports change.store
        , Maybe.map sendReport change.upload |> Maybe.withDefault Cmd.none
        , if change.focus then
            focusReportText

          else
            Cmd.none
        ]
    )


{-| The operations on the stored reports that the message causes, in order.
-}
reportStoreFor : Model -> Msg -> List Encode.Value
reportStoreFor model msg =
    (reportChangeOf msg (discardRestored msg model)).store


{-| The upload the message makes, if any.
-}
reportUploadFor : Model -> Msg -> Maybe Api.Upload
reportUploadFor model msg =
    (reportChangeOf msg (discardRestored msg model)).upload
        |> Maybe.map .request


storeReports : List Encode.Value -> Cmd Msg
storeReports operations =
    if List.isEmpty operations then
        Cmd.none

    else
        Ports.reportStore (Encode.list identity operations)


sendReport : { id : String, request : Api.Upload, files : List Outbox.Attachment } -> Cmd Msg
sendReport upload =
    case Decode.decodeValue (Decode.list File.decoder) (Encode.list .value upload.files) of
        Ok files ->
            Api.uploadReport upload.request files (ReportReplied upload.id)

        Err _ ->
            Task.succeed (ReportReplied upload.id (Outbox.Refused "The stored files cannot be read"))
                |> Task.perform identity


{-| Focuses the opened start form: its first field, or the form itself while
its start waits and no field can be changed.
-}
focusStartForm : Start.State -> Cmd Msg
focusStartForm start =
    Task.attempt (\_ -> NoOp)
        (Dom.focus
            (if start.wait == Nothing then
                "start-first-field"

             else
                "start-box"
            )
        )


{-| Focuses the first field when the projects arrive for a form that was opened
without any to choose from. A form that holds a refusal may have opened by
itself, so its focus is left alone.
-}
focusFirstListed : Start.State -> Cmd Msg
focusFirstListed before =
    if before.shown && before.wait == Nothing && before.refused == Nothing && before.beads == Nothing && Start.unlisted before then
        Ports.focusUnmoved "start-first-field"

    else
        Cmd.none


focusReportText : Cmd Msg
focusReportText =
    Task.attempt (\_ -> NoOp) (Dom.focus reportTextId)


{-| What a press on the notify button asks of the shell: to end the subscription
while the button shows notifications on, else to subscribe with docket's key.
Nothing for any other message, and without the button.
-}
pushFor : Model -> Msg -> Maybe Encode.Value
pushFor model msg =
    case msg of
        NotifyPressed ->
            Maybe.map2
                (\held found ->
                    if notificationsOn model held found then
                        Encode.object [ ( "off", Encode.bool True ) ]

                    else
                        Encode.object [ ( "on", Encode.string held.key ) ]
                )
                model.board.notifications
                model.push

        _ ->
            Nothing


{-| Whether notifications show as on for this device: as the owner's newest
change the board does not show says, else when docket holds the browser's
subscription.
-}
notificationsOn : Model -> Board.Notifications -> Push.Found -> Bool
notificationsOn model held found =
    case Sync.notifying model.sync of
        Just on ->
            on

        Nothing ->
            found.endpoint
                |> Maybe.map (\endpoint -> List.member endpoint held.devices)
                |> Maybe.withDefault False


{-| Reads what the shell reports of web push; anything else is NoOp.
-}
pushReportedMsg : Decode.Value -> Msg
pushReportedMsg value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.field "found" (Decode.map PushFound (Decode.nullable Push.foundDecoder))
            , Decode.field "turnedOn" (Decode.map PushTurnedOn Push.subscriptionDecoder)
            , Decode.field "turnedOff" (Decode.map PushTurnedOff Push.subscriptionDecoder)
            ]
        )
        value
        |> Result.withDefault NoOp


{-| Reads what the shell found in a test of the connection; anything else is
NoOp.
-}
connectionTestedMsg : Decode.Value -> Msg
connectionTestedMsg value =
    let
        finding : Decoder ConnectionRecord.Finding
        finding =
            Decode.oneOf
                [ Decode.field "offline" (Decode.succeed ConnectionRecord.Offline)
                , Decode.field "worker" (Decode.succeed ConnectionRecord.WorkerAnswered)
                , otherRoute
                ]

        -- A 5xx on the other route is no answer.
        otherRoute : Decoder ConnectionRecord.Finding
        otherRoute =
            Decode.map2 Tuple.pair (Decode.field "other" Decode.int) (Decode.field "status" Decode.int)
                |> Decode.andThen
                    (\( at, status ) ->
                        if status < 500 then
                            Decode.succeed (ConnectionRecord.OtherAnswered (Time.millisToPosix at))

                        else
                            Decode.fail "the other route did not answer"
                    )
    in
    Decode.decodeValue (Decode.map2 ConnectionTested (Decode.field "run" Decode.int) finding) value
        |> Result.withDefault NoOp


{-| Reads an event of the page as the shell saw it; anything else is NoOp.
-}
pageEventSeenMsg : Decode.Value -> Msg
pageEventSeenMsg value =
    let
        event : String -> Decoder ConnectionRecord.Event
        event name =
            case name of
                "hidden" ->
                    Decode.succeed ConnectionRecord.Hidden

                "shown" ->
                    Decode.succeed ConnectionRecord.Shown

                "reload" ->
                    Decode.succeed ConnectionRecord.Reload

                _ ->
                    Decode.fail ("unknown page event " ++ name)
    in
    Decode.decodeValue
        (Decode.map2 (\seen at -> PageEventSeen { event = seen, at = Time.millisToPosix at })
            (Decode.field "event" Decode.string |> Decode.andThen event)
            (Decode.field "at" Decode.int)
        )
        value
        |> Result.withDefault NoOp


{-| Reads what storage answers; anything else is NoOp.
-}
reportStoredMsg : Decode.Value -> Msg
reportStoredMsg value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.field "listed" (Decode.map ReportsListed (Decode.list Outbox.storedDecoder))
            , Decode.field "read"
                (Decode.map2 ReportRead
                    (Decode.field "id" Decode.string)
                    (recordDecoder
                        (Decode.field "found"
                            (Decode.map3 (\page refPage files -> { page = page, refPage = refPage, files = files })
                                (Decode.field "page" Decode.string)
                                (Decode.maybe (Decode.field "refPage" Decode.string))
                                (Decode.field "files"
                                    (Decode.list (Decode.map2 Outbox.Attachment (Decode.field "name" Decode.string) Decode.value))
                                )
                            )
                        )
                    )
                )
            ]
        )
        value
        |> Result.withDefault NoOp


{-| A read's answer, its found record read by the given decoder.
-}
recordDecoder : Decoder { page : String, refPage : Maybe String, files : List Outbox.Attachment } -> Decoder Outbox.Record
recordDecoder found =
    Decode.oneOf
        [ Decode.map Outbox.Found found
        , Decode.field "gone" (Decode.succeed Outbox.Gone)
        , Decode.field "unread" (Decode.succeed Outbox.Unread)
        ]


{-| Whether the box holds text or files, which a report put back would replace.
-}
boxHolds : Model -> Bool
boxHolds model =
    case model.reporter of
        Just reporter ->
            reporter.text /= "" || not (List.isEmpty reporter.files)

        Nothing ->
            False


{-| A refused typed answer goes back in its field, unless the owner has typed
there since.
-}
keepRefusedTyping : Sync.Reply -> Sync.Change -> Model -> Model
keepRefusedTyping reply replied model =
    case ( reply, replied.action ) of
        ( Sync.Refused _, Sync.Typed answer ) ->
            if String.trim (Maybe.withDefault "" (Dict.get replied.card model.typed)) == "" then
                { model | typed = Dict.insert replied.card answer model.typed }

            else
                model

        _ ->
            model


{-| The queue after a message that changes it by itself or by the owner's hand,
and the change to send now, if any; Nothing for every other message.
-}
changeOf : Model -> Msg -> Maybe ( Sync.Queue, Maybe Sync.Change )
changeOf model msg =
    case msg of
        AnswerPressed card answer ->
            changeCard model card (Sync.Pick answer)

        OptionKeyed card option ->
            changeCard model card (Sync.Pick option)

        LaterPressed card ->
            changeCard model card Sync.Park

        ParkKeyed card ->
            changeCard model card Sync.Park

        TypedUsed card ->
            typedChange model card

        TypedKeyed card ->
            typedChange model card

        UndoKeyed ->
            Maybe.map Tuple.second (undoOf model)

        SendPressed session ->
            sendChange model session

        SendKeyed session ->
            sendChange model session

        ClosePressed session ->
            Sync.closeTab model.page session model.sync

        RemoveConfirmed session ->
            removeChange model session

        MessageSubmitted key ->
            sendableBox key model
                |> Maybe.map
                    (\box ->
                        Sync.sendMessage model.page
                            { session = box.session, name = box.name, project = box.project, text = box.text }
                            model.sync
                    )

        MessagesDismissed session ->
            Just (Sync.dismissMessages model.page session model.sync)

        RenameSubmitted ->
            case submission model of
                Just (NewName renamed) ->
                    Just (Sync.rename model.page renamed model.sync)

                _ ->
                    Nothing

        EntryReadPressed entry ->
            Just (Sync.readEntry model.page entry model.sync)

        SchedulerPressed on ->
            Just (Sync.switchScheduler model.page on model.sync)

        PushTurnedOn device ->
            Just (Sync.turnNotifications model.page True device model.sync)

        PushTurnedOff device ->
            Just (Sync.turnNotifications model.page False device model.sync)

        RetryTicked ->
            Just (Sync.tick model.sync)

        _ ->
            Nothing


{-| The owner's change to a card; Nothing when a pending Send has locked it.
-}
changeCard : Model -> String -> Sync.Action -> Maybe ( Sync.Queue, Maybe Sync.Change )
changeCard model card action =
    if isLocked model card then
        Nothing

    else
        Just (Sync.change model.page card action (shownOn model card) model.sync)


sendChange : Model -> String -> Maybe ( Sync.Queue, Maybe Sync.Change )
sendChange model session =
    cardsToSend model session
        |> Maybe.map (\cards -> Sync.sendStack model.page session cards model.sync)


typedChange : Model -> String -> Maybe ( Sync.Queue, Maybe Sync.Change )
typedChange model card =
    typedAnswer model card
        |> Maybe.andThen (Sync.Typed >> changeCard model card)


{-| What the session's Work line calls it; Nothing when it has no line.
-}
workLabel : Model -> String -> Maybe String
workLabel model session =
    workTree model
        |> List.concatMap .sessions
        |> List.filter (\node -> node.id == session)
        |> List.head
        |> Maybe.map .label


{-| The owner's removing of a session the board holds, with the cards it has
that are neither sent nor withdrawn.
-}
removeChange : Model -> String -> Maybe ( Sync.Queue, Maybe Sync.Change )
removeChange model session =
    let
        onWork : Bool
        onWork =
            model.screen == "work"

        calledOnPage : Session -> String
        calledOnPage held =
            if onWork then
                Maybe.withDefault (calledNow model held) (workLabel model session)

            else
                calledNow model held
    in
    model.board.sessions
        |> List.filter (\s -> s.session == session)
        |> List.head
        |> Maybe.map
            (\s ->
                Sync.removeStack model.page
                    model.board.running
                    { session = session
                    , name = calledOnPage s
                    , project = s.project
                    , cards = s.cards |> List.filter (not << Board.isGone) |> List.map .id
                    , onWork = onWork
                    }
                    model.sync
            )


{-| What is typed for the card; a blank answer is none, and changes nothing.
-}
typedAnswer : Model -> String -> Maybe String
typedAnswer model card =
    Dict.get card model.typed
        |> Maybe.andThen
            (\answer ->
                if String.trim answer == "" then
                    Nothing

                else
                    Just answer
            )


undoOf : Model -> Maybe ( Maybe String, ( Sync.Queue, Maybe Sync.Change ) )
undoOf model =
    Sync.undo model.page model.board.undo (shownOn model) model.sync


{-| What the card shows of its state; open when the board does not hold it.
-}
shownOn : Model -> String -> Sync.Shown
shownOn model id =
    cardsOf model.board
        |> List.filter (\c -> c.id == id)
        |> List.head
        |> Maybe.map (drawnCard model >> (\c -> { status = c.status, answer = c.answer }))
        |> Maybe.withDefault { status = Open, answer = "" }


queuedBy : Model -> Msg -> Sync.Queue
queuedBy model msg =
    changeOf model msg
        |> Maybe.map Tuple.first
        |> Maybe.withDefault model.sync


{-| The request that makes one attempt at the change.
-}
changeRequest : String -> Sync.Change -> Api.Request
changeRequest page change =
    case change.action of
        Sync.Pick answer ->
            Api.answerRequest page change.id change.card answer

        Sync.Typed answer ->
            Api.answerRequest page change.id change.card answer

        Sync.Park ->
            Api.laterRequest page change.id change.card

        Sync.TakeBack _ ->
            Api.undoRequest page change.id change.card

        Sync.Send stackSend ->
            Api.sendRequest page change.id stackSend.session

        Sync.Notify notify ->
            Api.notificationsRequest page change.id notify.on notify.device

        Sync.SwitchScheduler switch ->
            Api.schedulerRequest page change.id switch.on

        Sync.Close session ->
            Api.closeRequest page change.id session

        Sync.Remove removed ->
            Api.removeRequest page change.id removed.session removed.cards

        Sync.Message message ->
            Api.messageRequest page change.id message.session message.text

        Sync.Dismiss dismissed ->
            Api.removeRequest page change.id dismissed.session []

        Sync.Rename renamed ->
            Api.renameRequest page change.id renamed.session renamed.name

        Sync.ReadEntry entry ->
            Api.readEntryRequest page change.id entry


{-| What the panel holds once a bead or an error arrives; a bead that is not
the one the panel waits for, and an error of another id, are left out.
-}
withBeadResult : String -> Result String Bead -> BeadPanel -> BeadPanel
withBeadResult id result panel =
    if id /= panel.id then
        panel

    else
        case result of
            Ok bead ->
                if bead.id == panel.id then
                    { panel | content = Piece.BeadShown bead }

                else
                    panel

            Err error ->
                { panel | content = Piece.BeadFailed error }


{-| Brings the asked line of an arrived file into view in the panel; nothing for
an error, an answer for another file, or a file asked with no line.
-}
scrollToFileLine : String -> String -> Result String Piece.FileContent -> Maybe FilePanel -> Cmd Msg
scrollToFileLine session path result panel =
    case fileLineScroll session path result panel of
        Just ( containerId, id ) ->
            scrollIntoViewIn containerId id

        Nothing ->
            Cmd.none


{-| The panel and line element to scroll to for an arrived file, or Nothing for
an error, an image, an answer for another session or path, a file asked with no
line, or a line the file does not have.
-}
fileLineScroll : String -> String -> Result String Piece.FileContent -> Maybe FilePanel -> Maybe ( String, String )
fileLineScroll session path result panel =
    case ( Result.toMaybe result |> Maybe.andThen textOfFile, panel ) of
        ( Just body, Just open ) ->
            case open.line of
                Just n ->
                    if session == open.session && path == open.path && n >= 1 && n <= List.length (Piece.fileLines body) then
                        Just ( "file-panel", "file-line-" ++ String.fromInt n )

                    else
                        Nothing

                Nothing ->
                    Nothing

        _ ->
            Nothing


textOfFile : Piece.FileContent -> Maybe String
textOfFile content =
    case content of
        Piece.FileShown body ->
            Just body

        Piece.FileColoured body _ ->
            Just body

        _ ->
            Nothing


{-| What the panel holds once a file or an error arrives; an answer for another
session or path than the one the panel waits for is left out.
-}
withFileResult : String -> String -> Result String Piece.FileContent -> FilePanel -> FilePanel
withFileResult session path result panel =
    if session /= panel.session || path /= panel.path then
        panel

    else
        case result of
            Ok content ->
                { panel | content = content }

            Err error ->
                { panel | content = Piece.FileFailed error }


{-| Whether the open box holds text or a file worth filing.
-}
hasReport : Model -> Bool
hasReport model =
    case model.reporter of
        Just reporter ->
            String.trim reporter.text /= "" || not (List.isEmpty reporter.files)

        Nothing ->
            False


closeReporter : Model -> Model
closeReporter model =
    { model | reporter = Nothing }


emptyReporter : Reporter
emptyReporter =
    { text = "", files = [] }


{-| A report that carries its model is that model, its screen with it, kept on
this page's id and the state the model does not encode (the bead requests made and in
flight); one without is replayed, and keeps those of this page too.
-}
restoreReport : Report -> Model -> Model
restoreReport report model =
    case report.model of
        Just saved ->
            { saved
                | page = model.page
                , sync = Sync.restored model.sync saved.sync
                , priorities = Priorities.restored model.priorities saved.priorities
                , reports = Outbox.restored model.reports saved.reports
                , start = Start.restored model.start saved.start
                , pageBuild = model.pageBuild
                , pageCommit = model.pageCommit
                , newerPage = model.newerPage
                , touch = model.touch
                , connectionRecord = model.connectionRecord
                , boardTag = model.boardTag
                , boardRestored = True
                , beadsInFlight = model.beadsInFlight
                , beadsTried = model.beadsTried
                , titleAwaited = model.titleAwaited
                , notice = model.notice
                , history = List.reverse report.messages
                , restoring = Nothing
                , reporter = Nothing
            }

        Nothing ->
            let
                replayed : Model
                replayed =
                    restore report.messages model
            in
            { replayed
                | boardRestored = True
                , sync = Sync.restored model.sync replayed.sync
                , priorities = Priorities.restored model.priorities replayed.priorities
                , reports = Outbox.restored model.reports replayed.reports
                , start = Start.restored model.start replayed.start
                , beadsInFlight = model.beadsInFlight
                , beadsTried = model.beadsTried
                , titleAwaited = model.titleAwaited
            }


withReporter : (Reporter -> Reporter) -> Model -> Model
withReporter change model =
    { model | reporter = Maybe.map change model.reporter }


{-| The messages a report carries: runs of typing cut to their last message,
then the whole cut to the budget. One filed on a tab other than Threads ends by
opening that tab, which a replay needs once the history no longer holds the switch.
-}
reportMessages : Model -> List Msg
reportMessages model =
    let
        kept : List Msg
        kept =
            withoutClosedImages model (messages model)
                |> withoutTypingRuns
                |> cutHistory (8 * 1024 * 1024)
    in
    if model.screen /= "board" then
        kept ++ [ TabOpened model.screen ]

    else
        kept


{-| What the report carries: the model, the messages cut to the budget, and the scroll.
-}
wholePage : List Msg -> Model -> Scroll -> Encode.Value
wholePage kept model scroll =
    pageObject model (encodeModel model) (List.map encodeMsg kept) scroll


{-| The page with the cards of each board docket served with an ETag named by
reference.
-}
referencePage : List Msg -> Model -> Scroll -> Encode.Value
referencePage kept model scroll =
    pageObject model (encodeReferenceModel model) (List.map encodeReferenceMsg kept) scroll


{-| A report's page: the page's commit and record, with its model and messages
as given in either form.
-}
pageObject : Model -> Encode.Value -> List Encode.Value -> Scroll -> Encode.Value
pageObject page model msgs scroll =
    Encode.object
        ([ ( "commit", Encode.string page.pageCommit )
         , ( "model", model )
         , ( "restoreFrom", Encode.string "model" )
         , ( "messages", Encode.list identity msgs )
         , ( "scroll", encodeScroll scroll )
         ]
            ++ (page.connectionRecord
                    |> Maybe.map (\record -> [ ( "connection", ConnectionRecord.report record ) ])
                    |> Maybe.withDefault []
               )
        )


{-| Of each run of typing in the report box, or on one card, the last message.
-}
withoutTypingRuns : List Msg -> List Msg
withoutTypingRuns msgs =
    let
        add : Msg -> List Msg -> List Msg
        add msg kept =
            case kept of
                next :: _ ->
                    if retypes next msg then
                        kept

                    else
                        msg :: kept

                [] ->
                    [ msg ]
    in
    List.foldr add [] msgs


{-| Whether the later message types over what the earlier one typed.
-}
retypes : Msg -> Msg -> Bool
retypes later earlier =
    case ( later, earlier ) of
        ( ReportTyped _, ReportTyped _ ) ->
            True

        ( StartPromptTyped _, StartPromptTyped _ ) ->
            True

        ( TypedChanged card _, TypedChanged before _ ) ->
            card == before

        ( MessageTyped key _, MessageTyped before _ ) ->
            key == before

        ( RenameTyped _, RenameTyped _ ) ->
            True

        _ ->
            False


{-| Blanks the data of every loaded image, except the last load when the open
file panel holds that same image, so the report carries one image at most.
-}
withoutClosedImages : Model -> List Msg -> List Msg
withoutClosedImages model msgs =
    let
        lastLoad : Maybe Int
        lastLoad =
            List.foldl
                (\msg ( index, found ) ->
                    case msg of
                        FileLoaded _ _ _ ->
                            ( index + 1, Just index )

                        _ ->
                            ( index + 1, found )
                )
                ( 0, Nothing )
                msgs
                |> Tuple.second

        stillOpen : String -> String -> Piece.FileContent -> Bool
        stillOpen session path content =
            case model.file of
                Just panel ->
                    panel.session == session && panel.path == path && panel.content == content

                Nothing ->
                    False

        blank : Int -> Msg -> Msg
        blank index msg =
            case msg of
                FileLoaded session path (Ok ((Piece.FileImage mime _) as content)) ->
                    if lastLoad == Just index && stillOpen session path content then
                        msg

                    else
                        FileLoaded session path (Ok (Piece.FileImage mime ""))

                _ ->
                    msg
    in
    List.indexedMap blank msgs


{-| The newest messages that fit the budget in UTF-8 bytes of their compact
JSON array. History before the message that last left the board empty is
dropped first, because that board draws no card; then whole messages go from
the oldest end.
-}
cutHistory : Int -> List Msg -> List Msg
cutHistory budget history =
    keepWithin budget (fromLastEmptyBoard history)


fromLastEmptyBoard : List Msg -> List Msg
fromLastEmptyBoard history =
    List.drop (lastEmptyBoardIndex history) history


{-| Where the last message that left the board empty stands, or 0 when none did.
The messages are walked oldest first, following the board as the page drew it.
-}
lastEmptyBoardIndex : List Msg -> Int
lastEmptyBoardIndex history =
    let
        visit : Msg -> { index : Int, board : Maybe Board, emptyAt : Int } -> { index : Int, board : Maybe Board, emptyAt : Int }
        visit msg seen =
            case boardDrawnBy msg seen.board of
                Just board ->
                    { index = seen.index + 1
                    , board = Just board
                    , emptyAt =
                        if isEmptyBoard board then
                            seen.index

                        else
                            seen.emptyAt
                    }

                Nothing ->
                    { seen | index = seen.index + 1 }
    in
    (List.foldl visit { index = 0, board = Nothing, emptyAt = 0 } history).emptyAt


{-| The board the message puts in place of the held one, if it draws one.
Changes with no board to merge into draw none.
-}
boardDrawnBy : Msg -> Maybe Board -> Maybe Board
boardDrawnBy msg held =
    case msg of
        BoardLoaded _ (Ok board) ->
            Just board

        BoardChanged _ changes ->
            held
                |> Maybe.andThen
                    (\board ->
                        if isStale changes board then
                            Nothing

                        else
                            Just (Board.merge changes board)
                    )

        _ ->
            Nothing


{-| A changes reply below the board's seq was overtaken by a later one.
-}
isStale : Board -> Board -> Bool
isStale changes board =
    changes.seq < board.seq


isEmptyBoard : Board -> Bool
isEmptyBoard board =
    not (List.any Board.hasThreads board.sessions)


keepWithin : Int -> List Msg -> List Msg
keepWithin budget history =
    let
        addWithin : Msg -> ( List Msg, Int ) -> ( List Msg, Int )
        addWithin msg ( kept, used ) =
            let
                next : Int
                next =
                    used + messageWidth msg + 1
            in
            if used < 0 || next > budget then
                ( kept, -1 )

            else
                ( msg :: kept, next )
    in
    List.foldr addWithin ( [], 1 ) history |> Tuple.first


messageWidth : Msg -> Int
messageWidth msg =
    Encode.encode 0 (encodeMsg msg) |> Bytes.Encode.getStringWidth


encodeScroll : Scroll -> Encode.Value
encodeScroll scroll =
    Encode.object [ ( "x", Encode.float scroll.x ), ( "y", Encode.float scroll.y ) ]


{-| The page's model without the reporter's state, the message history or the
bead requests in flight.
-}
encodeModel : Model -> Encode.Value
encodeModel model =
    encodeModelWithBoard [ ( "board", Board.encode model.board ) ] model


{-| The model with its board's cards named by reference and the ETag that says
which board they are of. The model as encodeModel writes it without an ETag, or
while its board is one restored from a report: those cards were not served with
the live docket's ETag.
-}
encodeReferenceModel : Model -> Encode.Value
encodeReferenceModel model =
    case ( model.boardTag, model.boardRestored ) of
        ( Just tag, False ) ->
            encodeModelWithBoard [ ( "boardTag", Encode.string tag ), ( "board", Board.encodeByRef model.board ) ] model

        _ ->
            encodeModel model


encodeModelWithBoard : List ( String, Encode.Value ) -> Model -> Encode.Value
encodeModelWithBoard board model =
    Encode.object
        (( "page", Encode.string model.page )
            :: board
            ++ [ ( "typed", Encode.dict identity Encode.string model.typed )
               , ( "open"
                 , Encode.set
                    (\( card, title ) -> Encode.object [ ( "card", Encode.string card ), ( "title", Encode.string title ) ])
                    model.open
                 )
               , ( "optionDetails", Encode.dict identity Encode.string model.optionDetails )
               , ( "focused", encodeMaybe model.focused )
               , ( "typing", encodeMaybe model.typing )
               , ( "bead", Maybe.map encodeBeadPanel model.bead |> Maybe.withDefault Encode.null )
               , ( "file", Maybe.map encodeFilePanel model.file |> Maybe.withDefault Encode.null )
               , ( "scrollPending", Encode.bool model.scrollPending )
               , ( "keyList", Encode.bool model.keyList )
               , ( "reportList", Encode.bool model.reportList )
               ]
            ++ encodePressed model.pressed
            ++ encodeOpenUnits model.openUnits
            ++ encodeOpenBriefings model.openBriefings
            ++ encodeOpenWaiting model.openWaiting
            ++ encodeOpenMessages model.openMessages
            ++ encodeFoldedProjects "foldedProjects" model.foldedProjects
            ++ encodeFoldedProjects "foldedBacklogProjects" model.foldedBacklogProjects
            ++ encodeBacklogLabels model.backlogLabels
            ++ encodeLayout model.layout
            ++ encodeBeadTitles model.beadTitles
            ++ encodeBeadHover model.beadHover
            ++ encodeSync model.sync
            ++ encodeBeadRef "focusedBead" model.focusedBead
            ++ encodeBeadRef "choosing" model.choosing
            ++ encodePriorities model.priorities
            ++ encodeReports model.reports
            ++ encodeConnection model.connection
            ++ encodePush model.push
            ++ encodeBoxes "shiftHeld" model.shiftHeld
            ++ encodeBoxes "shiftPressed" model.shiftPressed
            ++ encodeScreen model.screen
            ++ encodeBacklog model.backlog
            ++ encodeBoardArrived model.board.seq model.boardArrived
            ++ encodeStart model.start
            ++ encodeTicked model.ticked
            ++ encodeRemoving model.removing
            ++ encodeScrollAwaitsSend model.scrollAwaitsSend
            ++ encodeLost model.lost
            ++ encodeOpenQuotes model.earlier
            ++ encodeMessageBoxes model.messageBoxes
            ++ encodeRenameBox model.renameBox
            ++ encodeKeptPlaces model
        )


{-| The dialog of a lost thread; nothing when none is open, as a page saved
before it.
-}
encodeLost : Maybe LostThread -> List ( String, Encode.Value )
encodeLost held =
    case held of
        Just lost ->
            [ ( "lost"
              , Encode.object
                    [ ( "card", Encode.string lost.card )
                    , ( "question", Encode.string lost.question )
                    , ( "typed", Encode.string lost.typed )
                    , ( "sent", Encode.bool lost.sent )
                    , ( "escapable", Encode.bool lost.escapable )
                    ]
              )
            ]

        Nothing ->
            []


lostDecoder : Decoder LostThread
lostDecoder =
    Decode.map5 LostThread
        (Decode.field "card" Decode.string)
        (Decode.field "question" Decode.string)
        (Decode.field "typed" Decode.string)
        (Decode.field "sent" Decode.bool)
        (Decode.field "escapable" Decode.bool)


{-| The text of the backlog's field; nothing when empty, as a page saved before
it.
-}
encodeBacklogLabels : String -> List ( String, Encode.Value )
encodeBacklogLabels words =
    if words == "" then
        []

    else
        [ ( "backlogLabels", Encode.string words ) ]


{-| Nothing is written when no box is open.
-}
encodeMessageBoxes : List WorkTree.Box -> List ( String, Encode.Value )
encodeMessageBoxes boxes =
    if List.isEmpty boxes then
        []

    else
        [ ( "messageBoxes", Encode.list encodeMessageBox boxes ) ]


encodeMessageBox : WorkTree.Box -> Encode.Value
encodeMessageBox box =
    Encode.object
        [ ( "key", Encode.string box.key )
        , ( "session", Encode.string box.session )
        , ( "name", Encode.string box.name )
        , ( "project", Encode.string box.project )
        , ( "text", Encode.string box.text )
        ]


messageBoxDecoder : Decoder WorkTree.Box
messageBoxDecoder =
    Decode.map5 WorkTree.Box
        (Decode.field "key" Decode.string)
        (Decode.field "session" Decode.string)
        (Decode.field "name" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "text" Decode.string)


{-| Nothing is written when the box is not open.
-}
encodeRenameBox : Maybe RenameBox -> List ( String, Encode.Value )
encodeRenameBox open =
    case open of
        Just box ->
            [ ( "renameBox"
              , Encode.object
                    [ ( "session", Encode.string box.session )
                    , ( "project", Encode.string box.project )
                    , ( "text", Encode.string box.text )
                    ]
              )
            ]

        Nothing ->
            []


renameBoxDecoder : Decoder RenameBox
renameBoxDecoder =
    Decode.map3 RenameBox
        (Decode.field "session" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "text" Decode.string)


{-| The places of the sessions with a message, a box or a kept line, which may
need a line of their own; nothing is written when there are none.
-}
encodeKeptPlaces : Model -> List ( String, Encode.Value )
encodeKeptPlaces model =
    let
        extra : WorkTree.Extra
        extra =
            workExtra model

        shown : List String
        shown =
            List.map .session extra.boxes
                ++ List.map .session extra.messages
                ++ WorkTree.keptIds (Sync.refusedRenames model.sync) extra (drawnBoard model)

        lines : List String
        lines =
            model.board.running
                |> List.filter (\r -> List.any (\id -> id == r.session || List.member id r.formerly) shown)
                |> List.map .session

        kept : Dict String WorkTree.Place
        kept =
            Dict.filter (\id _ -> List.member id shown || List.member id lines) model.places
    in
    if Dict.isEmpty kept then
        []

    else
        [ ( "places", Encode.dict identity encodePlace kept ) ]


encodePlace : WorkTree.Place -> Encode.Value
encodePlace place =
    Encode.object [ ( "name", Encode.string place.name ), ( "projects", Encode.list Encode.string place.projects ) ]


placeDecoder : Decoder WorkTree.Place
placeDecoder =
    Decode.map2 WorkTree.Place
        (Decode.field "name" Decode.string)
        (Decode.field "projects" (Decode.list Decode.string))


{-| The open question and how it was asked; nothing when none is, as a page saved
before it.
-}
encodeRemoving : Maybe Removing -> List ( String, Encode.Value )
encodeRemoving removing =
    removing
        |> Maybe.map
            (\question ->
                [ ( "removing", Encode.string question.session )
                , ( "removingAsked", encodeAsked question.asked )
                ]
            )
        |> Maybe.withDefault []


encodeAsked : Asked -> Encode.Value
encodeAsked asked =
    Encode.string
        (case asked of
            UnderIdleMark ->
                "idle"

            UnderLanding ->
                "landing"

            OnStack ->
                "stack"
        )


askedDecoder : Decoder Asked
askedDecoder =
    Decode.string
        |> Decode.andThen
            (\asked ->
                case asked of
                    "idle" ->
                        Decode.succeed UnderIdleMark

                    "landing" ->
                        Decode.succeed UnderLanding

                    "stack" ->
                        Decode.succeed OnStack

                    _ ->
                        Decode.fail ("unknown removingAsked " ++ asked)
            )


{-| The saved question, given the restored drawn board: a page saved without how
it was asked takes that from the board.
-}
savedRemovingDecoder : Decoder (Maybe (Board -> Removing))
savedRemovingDecoder =
    let
        question : Maybe Asked -> String -> Board -> Removing
        question asked session board =
            { session = session
            , asked = Maybe.withDefault (howAsked board session) asked
            }
    in
    Decode.map2 (\session asked -> Maybe.map (question asked) session)
        (Decode.oneOf [ Decode.field "removing" (Decode.map Just Decode.string), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "removingAsked" (Decode.map Just askedDecoder), Decode.succeed Nothing ])


{-| The model with the saved question, read against its drawn board.
-}
withSavedQuestion : Maybe (Board -> Removing) -> Model -> Model
withSavedQuestion saved model =
    { model | removing = Maybe.map (\question -> question (drawnBoard model)) saved }


{-| The send a scroll waits for; nothing when none is, as a page saved before
it.
-}
encodeScrollAwaitsSend : Maybe String -> List ( String, Encode.Value )
encodeScrollAwaitsSend awaited =
    awaited
        |> Maybe.map (\session -> [ ( "scrollAwaitsSend", Encode.string session ) ])
        |> Maybe.withDefault []


{-| A set of boxes; nothing when empty, as a page saved before them.
-}
encodeBoxes : String -> Set String -> List ( String, Encode.Value )
encodeBoxes key boxes =
    if Set.isEmpty boxes then
        []

    else
        [ ( key, Encode.set Encode.string boxes ) ]


boxesDecoder : String -> Decoder (Set String)
boxesDecoder key =
    Decode.oneOf [ Decode.field key (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ]


{-| That an empty log's board has been read. A seq above 0 says by itself that a
board has been, so nothing else is written, as by a page saved before the flag.
-}
encodeBoardArrived : Int -> Bool -> List ( String, Encode.Value )
encodeBoardArrived seq arrived =
    if arrived && seq == 0 then
        [ ( "boardArrived", Encode.bool True ) ]

    else
        []


{-| The screen, unless it is the board's, which a page saved without one is.
-}
encodeScreen : String -> List ( String, Encode.Value )
encodeScreen screen =
    if screen == "board" then
        []

    else
        [ ( "screen", Encode.string screen ) ]


encodeBacklog : Maybe Backlog -> List ( String, Encode.Value )
encodeBacklog answered =
    case answered of
        Just backlog ->
            [ ( "backlog", Backlog.encode backlog ) ]

        Nothing ->
            []


{-| What the shell reported of web push; nothing before it did.
-}
encodePush : Maybe Push.Found -> List ( String, Encode.Value )
encodePush push =
    push
        |> Maybe.map (\found -> [ ( "push", Push.encodeFound found ) ])
        |> Maybe.withDefault []


{-| The start form and its start; nothing when it holds nothing.
-}
encodeStart : Start.State -> List ( String, Encode.Value )
encodeStart start =
    Start.encode start
        |> Maybe.map (\value -> [ ( "start", value ) ])
        |> Maybe.withDefault []


{-| The queue; nothing when it holds nothing, as a page saved before it.
-}
encodeSync : Sync.Queue -> List ( String, Encode.Value )
encodeSync queue =
    Sync.encode queue
        |> Maybe.map (\value -> [ ( "sync", value ) ])
        |> Maybe.withDefault []


{-| The bead under the key; nothing when none, as a page saved before it.
-}
encodeBeadRef : String -> Maybe Backlog.Ref -> List ( String, Encode.Value )
encodeBeadRef key held =
    held
        |> Maybe.map (\bead -> [ ( key, Encode.object (beadRefFields bead) ) ])
        |> Maybe.withDefault []


beadRefFields : Backlog.Ref -> List ( String, Encode.Value )
beadRefFields bead =
    [ ( "project", Encode.string bead.project ), ( "id", Encode.string bead.id ) ]


beadRefDecoder : Decoder Backlog.Ref
beadRefDecoder =
    Decode.map2 Backlog.Ref (Decode.field "project" Decode.string) (Decode.field "id" Decode.string)


{-| The ticked beads; nothing when none, as a page saved before them.
-}
encodeTicked : List Backlog.Ref -> List ( String, Encode.Value )
encodeTicked ticked =
    if List.isEmpty ticked then
        []

    else
        [ ( "ticked", Encode.list (beadRefFields >> Encode.object) ticked ) ]


{-| The queue of priorities; nothing when it holds nothing, as a page saved
before it.
-}
encodePriorities : Priorities.Queue -> List ( String, Encode.Value )
encodePriorities queue =
    Priorities.encode queue
        |> Maybe.map (\value -> [ ( "priorities", value ) ])
        |> Maybe.withDefault []


{-| The unsent reports; nothing when there never was one, as a page saved before them.
-}
encodeReports : Outbox.Queue -> List ( String, Encode.Value )
encodeReports reports =
    Outbox.encode reports
        |> Maybe.map (\value -> [ ( "reports", value ) ])
        |> Maybe.withDefault []


{-| What is known of the polls; nothing before any is, as a page saved before it.
-}
encodeConnection : Connection.State -> List ( String, Encode.Value )
encodeConnection connection =
    Connection.encode connection
        |> Maybe.map (\value -> [ ( "connection", value ) ])
        |> Maybe.withDefault []


{-| The order the page keeps; nothing when none, as a page saved before it.
-}
encodeLayout : Layout -> List ( String, Encode.Value )
encodeLayout layout =
    if List.isEmpty layout then
        []

    else
        [ ( "layout", Layout.encode layout ) ]


{-| The folded projects of one tab, under the field's name; nothing when none
is, as a page saved before folding.
-}
encodeFoldedProjects : String -> Set String -> List ( String, Encode.Value )
encodeFoldedProjects field folded =
    if Set.isEmpty folded then
        []

    else
        [ ( field, Encode.set Encode.string folded ) ]


{-| Reads what encodeFoldedProjects wrote; none when the field is left out.
-}
foldedProjectsDecoder : String -> Decoder (Set String)
foldedProjectsDecoder field =
    Decode.oneOf [ Decode.field field (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ]


{-| The units opened in the work tree; nothing when none is, as a page saved before them.
-}
encodeOpenUnits : Set ( String, String ) -> List ( String, Encode.Value )
encodeOpenUnits openUnits =
    if Set.isEmpty openUnits then
        []

    else
        [ ( "openUnits"
          , Encode.set
                (\( project, unit ) -> Encode.object [ ( "project", Encode.string project ), ( "unit", Encode.string unit ) ])
                openUnits
          )
        ]


{-| The open briefings; nothing when none is, as a page saved before them.
-}
encodeOpenBriefings : Set ( String, String ) -> List ( String, Encode.Value )
encodeOpenBriefings openBriefings =
    if Set.isEmpty openBriefings then
        []

    else
        [ ( "openBriefings"
          , Encode.set
                (\( session, source ) -> Encode.object [ ( "session", Encode.string session ), ( "source", Encode.string source ) ])
                openBriefings
          )
        ]


{-| The sessions with an open waiting message; nothing when none is, as a page
saved before them.
-}
encodeOpenWaiting : Set String -> List ( String, Encode.Value )
encodeOpenWaiting openWaiting =
    if Set.isEmpty openWaiting then
        []

    else
        [ ( "openWaiting", Encode.set Encode.string openWaiting ) ]


{-| The open messages of sessions; nothing when none is open, as a page saved
before them.
-}
encodeOpenMessages : Set ( String, String ) -> List ( String, Encode.Value )
encodeOpenMessages openMessages =
    if Set.isEmpty openMessages then
        []

    else
        [ ( "openMessages"
          , Encode.set
                (\( session, part ) -> Encode.object [ ( "session", Encode.string session ), ( "part", Encode.string part ) ])
                openMessages
          )
        ]


{-| How the shown cards were drawn when the press began; nothing outside a press,
as a page saved before presses were recorded.
-}
encodePressed : Maybe (Dict String Held) -> List ( String, Encode.Value )
encodePressed pressed =
    case pressed of
        Just cards ->
            [ ( "pressed", Encode.dict identity encodeHeld cards ) ]

        Nothing ->
            []


encodeHeld : Held -> Encode.Value
encodeHeld held =
    Encode.object
        [ ( "folded", Encode.bool held.drawn.folded )
        , ( "controls", Encode.bool held.drawn.controls )
        , ( "typed", encodeMaybe held.drawn.typed )
        , ( "unsent", Encode.bool held.note.unsent )
        , ( "sending", Encode.bool held.note.sending )
        , ( "refused", encodeMaybe held.note.refused )
        ]


heldDecoder : Decoder Held
heldDecoder =
    Decode.map2 Held
        (Decode.map3 Piece.Drawn
            (Decode.field "folded" Decode.bool)
            (Decode.field "controls" Decode.bool)
            (Decode.field "typed" (Decode.nullable Decode.string))
        )
        (Decode.map3 Note
            (Decode.field "unsent" Decode.bool)
            (Decode.field "sending" Decode.bool)
            (Decode.field "refused" (Decode.nullable Decode.string))
        )


{-| The titles of beads asked for; nothing when none is, as a page saved before them.
-}
encodeBeadTitles : Dict String String -> List ( String, Encode.Value )
encodeBeadTitles titles =
    if Dict.isEmpty titles then
        []

    else
        [ ( "beadTitles", Encode.dict identity Encode.string titles ) ]


{-| The hovered bead link; nothing when none is, as a page saved before it.
-}
encodeBeadHover : Maybe BeadHover -> List ( String, Encode.Value )
encodeBeadHover maybeHover =
    case maybeHover of
        Nothing ->
            []

        Just hover ->
            [ ( "beadHover"
              , Encode.object
                    [ ( "id", Encode.string hover.id )
                    , ( "anchor", Encode.object [ ( "left", Encode.float hover.anchor.left ), ( "bottom", Encode.float hover.anchor.bottom ) ] )
                    , ( "error", encodeMaybe hover.error )
                    ]
              )
            ]


encodeBeadPanel : BeadPanel -> Encode.Value
encodeBeadPanel panel =
    Encode.object
        (( "id", Encode.string panel.id )
            :: (case panel.content of
                    Piece.BeadLoading ->
                        [ ( "state", Encode.string "loading" ) ]

                    Piece.BeadShown bead ->
                        [ ( "state", Encode.string "shown" ), ( "bead", Bead.encode bead ) ]

                    Piece.BeadFailed error ->
                        [ ( "state", Encode.string "error" ), ( "error", Encode.string error ) ]
               )
        )


beadPanelDecoder : Decoder BeadPanel
beadPanelDecoder =
    Decode.map2 BeadPanel
        (Decode.field "id" Decode.string)
        (Decode.field "state" Decode.string
            |> Decode.andThen
                (\state ->
                    case state of
                        "loading" ->
                            Decode.succeed Piece.BeadLoading

                        "shown" ->
                            Decode.map Piece.BeadShown (Decode.field "bead" Bead.decoder)

                        "error" ->
                            Decode.map Piece.BeadFailed (Decode.field "error" Decode.string)

                        _ ->
                            Decode.fail ("unknown bead panel state " ++ state)
                )
        )


encodeFilePanel : FilePanel -> Encode.Value
encodeFilePanel panel =
    Encode.object
        (( "session", Encode.string panel.session )
            :: ( "path", Encode.string panel.path )
            :: ( "line", Maybe.map Encode.int panel.line |> Maybe.withDefault Encode.null )
            :: encodeFileContent panel.content
        )


encodeFileContent : Piece.FileContent -> List ( String, Encode.Value )
encodeFileContent content =
    case content of
        Piece.FileLoading ->
            [ ( "state", Encode.string "loading" ) ]

        Piece.FileShown text ->
            encodeShownText text

        -- A report holds the text alone, so a coloured file is no larger in it than a plain one.
        Piece.FileColoured text _ ->
            encodeShownText text

        Piece.FileImage mime data ->
            [ ( "state", Encode.string "image" ), ( "type", Encode.string mime ), ( "data", Encode.string data ) ]

        Piece.FileFailed error ->
            [ ( "state", Encode.string "error" ), ( "error", Encode.string error ) ]


encodeShownText : String -> List ( String, Encode.Value )
encodeShownText text =
    [ ( "state", Encode.string "shown" ), ( "text", Encode.string text ) ]


filePanelDecoder : Decoder FilePanel
filePanelDecoder =
    Decode.map4 FilePanel
        (Decode.field "session" Decode.string)
        (Decode.field "path" Decode.string)
        fileContentDecoder
        (Decode.oneOf [ Decode.field "line" (Decode.nullable Decode.int), Decode.succeed Nothing ])


fileContentDecoder : Decoder Piece.FileContent
fileContentDecoder =
    Decode.field "state" Decode.string
        |> Decode.andThen
            (\state ->
                case state of
                    "loading" ->
                        Decode.succeed Piece.FileLoading

                    "shown" ->
                        Decode.map Piece.FileShown (Decode.field "text" Decode.string)

                    "image" ->
                        Decode.map2 Piece.FileImage (Decode.field "type" Decode.string) (Decode.field "data" Decode.string)

                    "error" ->
                        Decode.map Piece.FileFailed (Decode.field "error" Decode.string)

                    _ ->
                        Decode.fail ("unknown file panel state " ++ state)
            )


encodeMaybe : Maybe String -> Encode.Value
encodeMaybe =
    Maybe.map Encode.string >> Maybe.withDefault Encode.null


{-| A recorded message with the cards of a board served with an ETag named by
reference.
-}
encodeReferenceMsg : Msg -> Encode.Value
encodeReferenceMsg msg =
    case msg of
        BoardLoaded (Just tag) (Ok board) ->
            tagged "BoardLoaded" [ ( "board", Board.encodeByRef board ), ( "tag", Encode.string tag ) ]

        BoardChanged (Just tag) changes ->
            tagged "BoardChanged" [ ( "board", Board.encodeByRef changes ), ( "tag", Encode.string tag ) ]

        _ ->
            encodeMsg msg


{-| JSON for a recorded message. An HTTP error is kept as its text only.
-}
encodeMsg : Msg -> Encode.Value
encodeMsg msg =
    case msg of
        Started ->
            tagged "Started" []

        BoardLoaded tag (Ok board) ->
            tagged "BoardLoaded" [ ( "board", Board.encode board ), ( "tag", encodeMaybe tag ) ]

        BoardChanged tag changes ->
            tagged "BoardChanged" [ ( "board", Board.encode changes ), ( "tag", encodeMaybe tag ) ]

        BoardUnchanged ->
            tagged "BoardUnchanged" []

        ReportDraggedOver ->
            tagged "ReportDraggedOver" []

        BoardLoaded _ (Err error) ->
            tagged "BoardLoaded" [ ( "error", Encode.string (httpErrorText error) ) ]

        AnswerPressed card answer ->
            tagged "AnswerPressed" [ ( "card", Encode.string card ), ( "answer", Encode.string answer ) ]

        LaterPressed card ->
            tagged "LaterPressed" [ ( "card", Encode.string card ) ]

        TypedChanged card typed ->
            tagged "TypedChanged" [ ( "card", Encode.string card ), ( "text", Encode.string typed ) ]

        TypedUsed card ->
            tagged "TypedUsed" [ ( "card", Encode.string card ) ]

        TypedKeyed card ->
            tagged "TypedKeyed" [ ( "card", Encode.string card ) ]

        SendPressed session ->
            tagged "SendPressed" [ ( "session", Encode.string session ) ]

        SendKeyed session ->
            tagged "SendKeyed" [ ( "session", Encode.string session ) ]

        ClosePressed session ->
            tagged "ClosePressed" [ ( "session", Encode.string session ) ]

        SuccessorPressed session ->
            tagged "SuccessorPressed" [ ( "session", Encode.string session ) ]

        MessagePressed session project ->
            tagged "MessagePressed" [ ( "session", Encode.string session ), ( "project", Encode.string project ) ]

        MessageTyped key typed ->
            tagged "MessageTyped" [ ( "key", Encode.string key ), ( "text", Encode.string typed ) ]

        MessageSubmitted key ->
            tagged "MessageSubmitted" [ ( "key", Encode.string key ) ]

        MessageCancelled key ->
            tagged "MessageCancelled" [ ( "key", Encode.string key ) ]

        RenamePressed session project ->
            tagged "RenamePressed" [ ( "session", Encode.string session ), ( "project", Encode.string project ) ]

        RenameTyped typedName ->
            tagged "RenameTyped" [ ( "text", Encode.string typedName ) ]

        RenameSubmitted ->
            tagged "RenameSubmitted" []

        RenameCancelled ->
            tagged "RenameCancelled" []

        MessagesDismissed session ->
            tagged "MessagesDismissed" [ ( "session", Encode.string session ) ]

        EntryReadPressed entry ->
            tagged "EntryReadPressed" [ ( "entry", Encode.string entry ) ]

        RefusedMessageDismissed change ->
            tagged "RefusedMessageDismissed" [ ( "change", Encode.string change ) ]

        RemovePressed session ->
            tagged "RemovePressed" [ ( "session", Encode.string session ) ]

        RemoveConfirmed session ->
            tagged "RemoveConfirmed" [ ( "session", Encode.string session ) ]

        RemoveDeclined ->
            tagged "RemoveDeclined" []

        Tick time ->
            tagged "Tick" [ ( "millis", Encode.int (Time.posixToMillis time) ) ]

        BacklogTick time ->
            tagged "BacklogTick" [ ( "millis", Encode.int (Time.posixToMillis time) ) ]

        BacklogLoaded (Ok backlog) ->
            tagged "BacklogLoaded" [ ( "backlog", Backlog.encode backlog ) ]

        BacklogLoaded (Err error) ->
            tagged "BacklogLoaded" [ ( "error", Encode.string error ) ]

        BeadFocused bead ->
            tagged "BeadFocused" (beadRefFields bead)

        BeadMoved bead ->
            tagged "BeadMoved" (beadRefFields bead)

        ChoicesOpened bead ->
            tagged "ChoicesOpened" (beadRefFields bead)

        ChoicesClosed ->
            tagged "ChoicesClosed" []

        PriorityChosen bead priority ->
            tagged "PriorityChosen" (( "priority", Encode.int priority ) :: beadRefFields bead)

        TabOpened screen ->
            tagged "TabOpened" [ ( "screen", Encode.string screen ) ]

        ClockRead offset ->
            tagged "ClockRead" [ ( "offset", Encode.int offset ) ]

        ReplyTimed time ->
            tagged "ReplyTimed" [ ( "millis", Encode.int (Time.posixToMillis time) ) ]

        DetailToggled card title isOpen ->
            tagged "DetailToggled" [ ( "card", Encode.string card ), ( "title", Encode.string title ), ( "open", Encode.bool isOpen ) ]

        BriefingToggled session source isOpen ->
            tagged "BriefingToggled" [ ( "session", Encode.string session ), ( "source", Encode.string source ), ( "open", Encode.bool isOpen ) ]

        WaitingToggled session isOpen ->
            tagged "WaitingToggled" [ ( "session", Encode.string session ), ( "open", Encode.bool isOpen ) ]

        LastMessageToggled session part isOpen ->
            tagged "LastMessageToggled" [ ( "session", Encode.string session ), ( "part", Encode.string part ), ( "open", Encode.bool isOpen ) ]

        ProjectToggled project ->
            tagged "ProjectToggled" [ ( "project", Encode.string project ) ]

        WorkSessionPressed project session ->
            tagged "WorkSessionPressed" [ ( "project", Encode.string project ), ( "session", Encode.string session ) ]

        BacklogProjectToggled folder ->
            tagged "BacklogProjectToggled" [ ( "project", Encode.string folder ) ]

        BacklogLabelsTyped words ->
            tagged "BacklogLabelsTyped" [ ( "text", Encode.string words ) ]

        UnitToggled project unit ->
            tagged "UnitToggled" [ ( "project", Encode.string project ), ( "unit", Encode.string unit ) ]

        CardMoved card ->
            tagged "CardMoved" [ ( "card", Encode.string card ) ]

        GlideMeasured card offset ->
            tagged "GlideMeasured" [ ( "card", Encode.string card ), ( "offset", Maybe.map Encode.float offset |> Maybe.withDefault Encode.null ) ]

        OptionKeyed card option ->
            tagged "OptionKeyed" [ ( "card", Encode.string card ), ( "option", Encode.string option ) ]

        ParkKeyed card ->
            tagged "ParkKeyed" [ ( "card", Encode.string card ) ]

        UndoKeyed ->
            tagged "UndoKeyed" []

        NotifyPressed ->
            tagged "NotifyPressed" []

        SchedulerPressed on ->
            tagged "SchedulerPressed" [ ( "on", Encode.bool on ) ]

        PushFound found ->
            tagged "PushFound" [ ( "found", Maybe.map Push.encodeFound found |> Maybe.withDefault Encode.null ) ]

        PushTurnedOn device ->
            tagged "PushTurnedOn" [ ( "subscription", Push.encodeSubscription device ) ]

        PushTurnedOff device ->
            tagged "PushTurnedOff" [ ( "subscription", Push.encodeSubscription device ) ]

        ChangeReplied id reply ->
            tagged "ChangeReplied" (( "change", Encode.string id ) :: encodeReply reply)

        RetryTicked ->
            tagged "RetryTicked" []

        DetailsKeyed card ->
            tagged "DetailsKeyed" [ ( "card", Encode.string card ) ]

        OptionDetailsKeyed card option ->
            tagged "OptionDetailsKeyed" [ ( "card", Encode.string card ), ( "option", Encode.string option ) ]

        TypeKeyed card ->
            tagged "TypeKeyed" [ ( "card", Encode.string card ) ]

        TypingLeft card ->
            tagged "TypingLeft" [ ( "card", Encode.string card ) ]

        CardFocused card ->
            tagged "CardFocused" [ ( "card", Encode.string card ) ]

        ChipPressed card ->
            tagged "ChipPressed" [ ( "card", Encode.string card ) ]

        FieldFocused card ->
            tagged "FieldFocused" [ ( "card", Encode.string card ) ]

        FieldBlurred card ->
            tagged "FieldBlurred" [ ( "card", Encode.string card ) ]

        ReportOpened ->
            tagged "ReportOpened" []

        ReportClosed ->
            tagged "ReportClosed" []

        BeadOpened id project ->
            tagged "BeadOpened" [ ( "id", Encode.string id ), ( "project", Encode.string project ) ]

        BeadLoaded id (Ok bead) ->
            tagged "BeadLoaded" [ ( "id", Encode.string id ), ( "bead", Bead.encode bead ) ]

        BeadLoaded id (Err error) ->
            tagged "BeadLoaded" [ ( "id", Encode.string id ), ( "error", Encode.string error ) ]

        EarlierPressed card earlier ->
            tagged "EarlierPressed" [ ( "card", Encode.string card ), ( "earlier", Encode.string earlier ) ]

        EarlierLoaded card (Ok earlier) ->
            tagged "EarlierLoaded" [ ( "card", Encode.string card ), ( "earlier", Board.encodeCard earlier ) ]

        EarlierLoaded card (Err error) ->
            tagged "EarlierLoaded" [ ( "card", Encode.string card ), ( "error", Encode.string error ) ]

        BeadHovered id project anchor ->
            tagged "BeadHovered"
                [ ( "id", Encode.string id )
                , ( "project", Encode.string project )
                , ( "anchor", Encode.object [ ( "left", Encode.float anchor.left ), ( "bottom", Encode.float anchor.bottom ) ] )
                ]

        BeadHoverEnded ->
            tagged "BeadHoverEnded" []

        BeadTitled id (Ok bead) ->
            tagged "BeadTitled" [ ( "id", Encode.string id ), ( "bead", Bead.encode bead ) ]

        BeadTitled id (Err error) ->
            tagged "BeadTitled" [ ( "id", Encode.string id ), ( "error", Encode.string error ) ]

        BeadClosed ->
            tagged "BeadClosed" []

        KeyListToggled ->
            tagged "KeyListToggled" []

        KeyListClosed ->
            tagged "KeyListClosed" []

        ReportListToggled ->
            tagged "ReportListToggled" []

        ReportListClosed ->
            tagged "ReportListClosed" []

        LostThreadEscapable card ->
            tagged "LostThreadEscapable" [ ( "card", Encode.string card ) ]

        LostThreadClosed ->
            tagged "LostThreadClosed" []

        FileOpened session path line ->
            tagged "FileOpened"
                [ ( "session", Encode.string session )
                , ( "path", Encode.string path )
                , ( "line", Maybe.map Encode.int line |> Maybe.withDefault Encode.null )
                ]

        FileLoaded session path (Ok content) ->
            tagged "FileLoaded" [ ( "session", Encode.string session ), ( "path", Encode.string path ), ( "content", Encode.object (encodeFileContent content) ) ]

        FileLoaded session path (Err error) ->
            tagged "FileLoaded" [ ( "session", Encode.string session ), ( "path", Encode.string path ), ( "error", Encode.string error ) ]

        FileClosed ->
            tagged "FileClosed" []

        EscapePressed ->
            tagged "EscapePressed" []

        ReportTyped typed ->
            tagged "ReportTyped" [ ( "text", Encode.string typed ) ]

        ShiftPressed box ->
            tagged "ShiftPressed" [ ( "box", Encode.string box ) ]

        ShiftReleased box ->
            tagged "ShiftReleased" [ ( "box", Encode.string box ) ]

        ReportFilesPicked files ->
            tagged "ReportFilesPicked" [ ( "names", Encode.list (Encode.string << .name) files ) ]

        ReportSubmitted ->
            tagged "ReportSubmitted" []

        ReportScrolled scroll ->
            tagged "ReportScrolled" [ ( "scroll", encodeScroll scroll ) ]

        ReportReplied id reply ->
            tagged "ReportReplied" (( "id", Encode.string id ) :: encodeReportReply reply)

        ReportsListed stored ->
            tagged "ReportsListed" [ ( "reports", Encode.list Outbox.encodeStored stored ) ]

        ReportRead id record ->
            tagged "ReportRead" (( "id", Encode.string id ) :: encodeRecord record)

        ReportPutBack id ->
            tagged "ReportPutBack" [ ( "id", Encode.string id ) ]

        ReportDiscarded id ->
            tagged "ReportDiscarded" [ ( "id", Encode.string id ) ]

        ReportLoaded result ->
            tagged "ReportLoaded" (encodeResult (Result.map (\_ -> "") result))

        PressStarted ->
            tagged "PressStarted" []

        PressEnded ->
            tagged "PressEnded" []

        PageServed _ reply ->
            encodeMsg reply

        ReloadPressed ->
            tagged "ReloadPressed" []

        VisibilityChanged visibility ->
            tagged "VisibilityChanged" [ ( "visible", Encode.bool (visibility == Browser.Events.Visible) ) ]

        StartOpened ->
            tagged "StartOpened" []

        StartClosed ->
            tagged "StartClosed" []

        ProjectsLoaded (Ok projects) ->
            tagged "ProjectsLoaded" [ ( "projects", Encode.list Encode.string projects ) ]

        ProjectsLoaded (Err error) ->
            tagged "ProjectsLoaded" [ ( "error", Encode.string error ) ]

        StartProjectPicked project ->
            tagged "StartProjectPicked" [ ( "project", Encode.string project ) ]

        StartModePicked mode ->
            tagged "StartModePicked" [ ( "mode", Encode.string mode ) ]

        StartPromptTyped prompt ->
            tagged "StartPromptTyped" [ ( "text", Encode.string prompt ) ]

        StartSubmitted ->
            tagged "StartSubmitted" []

        BeadTicked bead ->
            tagged "BeadTicked" (beadRefFields bead)

        SelectionStartPressed ->
            tagged "SelectionStartPressed" []

        CheckTimed _ reply ->
            encodeMsg reply

        ConnectionTested _ _ ->
            tagged "ConnectionTested" []

        PageEventSeen _ ->
            tagged "PageEventSeen" []

        NoOp ->
            tagged "NoOp" []


encodeReportReply : Outbox.Reply -> List ( String, Encode.Value )
encodeReportReply reply =
    case reply of
        Outbox.Filed id ->
            [ ( "filed", Encode.string id ) ]

        Outbox.Refused why ->
            [ ( "refused", Encode.string why ) ]

        Outbox.Conflicted why ->
            [ ( "conflicted", Encode.string why ) ]

        Outbox.Failed ->
            []


reportReplyDecoder : Decoder Outbox.Reply
reportReplyDecoder =
    Decode.oneOf
        [ Decode.map Outbox.Filed (Decode.field "filed" Decode.string)
        , Decode.map Outbox.Refused (Decode.field "refused" Decode.string)
        , Decode.map Outbox.Conflicted (Decode.field "conflicted" Decode.string)
        , Decode.succeed Outbox.Failed
        ]


{-| A read's answer as it is recorded: of a found record, the file names only.
-}
encodeRecord : Outbox.Record -> List ( String, Encode.Value )
encodeRecord record =
    case record of
        Outbox.Found found ->
            [ ( "found", Encode.list (Encode.string << .name) found.files ) ]

        Outbox.Gone ->
            [ ( "gone", Encode.bool True ) ]

        Outbox.Unread ->
            [ ( "unread", Encode.bool True ) ]


encodeReply : Sync.Reply -> List ( String, Encode.Value )
encodeReply reply =
    case reply of
        Sync.Landed seq ->
            [ ( "seq", Encode.int seq ) ]

        Sync.Refused why ->
            [ ( "refused", Encode.string why ) ]

        Sync.Failed ->
            []


replyDecoder : Decoder Sync.Reply
replyDecoder =
    Decode.oneOf
        [ Decode.map Sync.Landed (Decode.field "seq" Decode.int)
        , Decode.map Sync.Refused (Decode.field "refused" Decode.string)
        , Decode.succeed Sync.Failed
        ]


encodeResult : Result String String -> List ( String, Encode.Value )
encodeResult result =
    case result of
        Ok id ->
            [ ( "ok", Encode.string id ) ]

        Err error ->
            [ ( "error", Encode.string error ) ]


tagged : String -> List ( String, Encode.Value ) -> Encode.Value
tagged name fields =
    Encode.object (( "type", Encode.string name ) :: fields)


httpErrorText : Http.Error -> String
httpErrorText error =
    case error of
        Http.BadUrl url ->
            "bad url " ++ url

        Http.Timeout ->
            "timeout"

        Http.NetworkError ->
            "network error"

        Http.BadStatus status ->
            "bad status " ++ String.fromInt status

        Http.BadBody body ->
            "bad body " ++ body


{-| Decodes what encodeMsg wrote; an HTTP error comes back as a network error.
-}
msgDecoder : Decoder Msg
msgDecoder =
    Decode.field "type" Decode.string
        |> Decode.andThen
            (\name ->
                case name of
                    "Started" ->
                        Decode.succeed Started

                    "BoardLoaded" ->
                        Decode.oneOf
                            [ Decode.map2 (\tag board -> BoardLoaded tag (Ok board))
                                recordedTagDecoder
                                (Decode.field "board" Board.decoder)
                            , Decode.map (\_ -> BoardLoaded Nothing (Err Http.NetworkError)) (Decode.field "error" Decode.string)
                            ]

                    "BoardChanged" ->
                        Decode.map2 BoardChanged recordedTagDecoder (Decode.field "board" Board.decoder)

                    "BoardUnchanged" ->
                        Decode.succeed BoardUnchanged

                    "ReportDraggedOver" ->
                        Decode.succeed ReportDraggedOver

                    "AnswerPressed" ->
                        Decode.map2 AnswerPressed (Decode.field "card" Decode.string) (Decode.field "answer" Decode.string)

                    "LaterPressed" ->
                        Decode.map LaterPressed (Decode.field "card" Decode.string)

                    "TypedChanged" ->
                        Decode.map2 TypedChanged (Decode.field "card" Decode.string) (Decode.field "text" Decode.string)

                    "TypedUsed" ->
                        Decode.map TypedUsed (Decode.field "card" Decode.string)

                    "TypedKeyed" ->
                        Decode.map TypedKeyed (Decode.field "card" Decode.string)

                    "SendPressed" ->
                        Decode.map SendPressed (Decode.field "session" Decode.string)

                    "SendKeyed" ->
                        Decode.map SendKeyed (Decode.field "session" Decode.string)

                    "ClosePressed" ->
                        Decode.map ClosePressed (Decode.field "session" Decode.string)

                    "SuccessorPressed" ->
                        Decode.map SuccessorPressed (Decode.field "session" Decode.string)

                    "MessagePressed" ->
                        Decode.map2 MessagePressed (Decode.field "session" Decode.string) (Decode.field "project" Decode.string)

                    "MessageTyped" ->
                        Decode.map2 MessageTyped (Decode.field "key" Decode.string) (Decode.field "text" Decode.string)

                    "MessageSubmitted" ->
                        Decode.map MessageSubmitted (Decode.field "key" Decode.string)

                    "MessageCancelled" ->
                        Decode.map MessageCancelled (Decode.field "key" Decode.string)

                    "RenamePressed" ->
                        Decode.map2 RenamePressed (Decode.field "session" Decode.string) (Decode.field "project" Decode.string)

                    "RenameTyped" ->
                        Decode.map RenameTyped (Decode.field "text" Decode.string)

                    "RenameSubmitted" ->
                        Decode.succeed RenameSubmitted

                    "RenameCancelled" ->
                        Decode.succeed RenameCancelled

                    "MessagesDismissed" ->
                        Decode.map MessagesDismissed (Decode.field "session" Decode.string)

                    "EntryReadPressed" ->
                        Decode.map EntryReadPressed (Decode.field "entry" Decode.string)

                    "RefusedMessageDismissed" ->
                        Decode.map RefusedMessageDismissed (Decode.field "change" Decode.string)

                    "RemovePressed" ->
                        Decode.map RemovePressed (Decode.field "session" Decode.string)

                    "RemoveConfirmed" ->
                        Decode.map RemoveConfirmed (Decode.field "session" Decode.string)

                    "RemoveDeclined" ->
                        Decode.succeed RemoveDeclined

                    "ActionDone" ->
                        Decode.succeed NoOp

                    "Tick" ->
                        Decode.map (Tick << Time.millisToPosix) (Decode.field "millis" Decode.int)

                    "BacklogTick" ->
                        Decode.map (BacklogTick << Time.millisToPosix) (Decode.field "millis" Decode.int)

                    "BacklogLoaded" ->
                        Decode.map BacklogLoaded
                            (Decode.oneOf
                                [ Decode.map Ok (Decode.field "backlog" Backlog.decoder)
                                , Decode.map Err (Decode.field "error" Decode.string)
                                ]
                            )

                    "BeadFocused" ->
                        Decode.map BeadFocused beadRefDecoder

                    "BeadMoved" ->
                        Decode.map BeadMoved beadRefDecoder

                    "ChoicesOpened" ->
                        Decode.map ChoicesOpened beadRefDecoder

                    "ChoicesClosed" ->
                        Decode.succeed ChoicesClosed

                    "PriorityChosen" ->
                        Decode.map2 PriorityChosen beadRefDecoder (Decode.field "priority" Decode.int)

                    "TabOpened" ->
                        Decode.map TabOpened (Decode.field "screen" Decode.string)

                    "ClockRead" ->
                        Decode.map ClockRead (Decode.field "offset" Decode.int)

                    "ReplyTimed" ->
                        Decode.map (ReplyTimed << Time.millisToPosix) (Decode.field "millis" Decode.int)

                    "DetailToggled" ->
                        Decode.map3 DetailToggled (Decode.field "card" Decode.string) (Decode.field "title" Decode.string) (Decode.field "open" Decode.bool)

                    "WaitingToggled" ->
                        Decode.map2 WaitingToggled (Decode.field "session" Decode.string) (Decode.field "open" Decode.bool)

                    "BriefingToggled" ->
                        Decode.map3 BriefingToggled (Decode.field "session" Decode.string) (Decode.field "source" Decode.string) (Decode.field "open" Decode.bool)

                    "LastMessageToggled" ->
                        Decode.map3 LastMessageToggled (Decode.field "session" Decode.string) (Decode.field "part" Decode.string) (Decode.field "open" Decode.bool)

                    "ProjectToggled" ->
                        Decode.map ProjectToggled (Decode.field "project" Decode.string)

                    "WorkSessionPressed" ->
                        Decode.map2 WorkSessionPressed (Decode.field "project" Decode.string) (Decode.field "session" Decode.string)

                    "BacklogProjectToggled" ->
                        Decode.map BacklogProjectToggled (Decode.field "project" Decode.string)

                    "BacklogLabelsTyped" ->
                        Decode.map BacklogLabelsTyped (Decode.field "text" Decode.string)

                    "UnitToggled" ->
                        Decode.map2 UnitToggled (Decode.field "project" Decode.string) (Decode.field "unit" Decode.string)

                    "CardFocused" ->
                        Decode.map CardFocused (Decode.field "card" Decode.string)

                    "CardMoved" ->
                        Decode.map CardMoved (Decode.field "card" Decode.string)

                    "GlideMeasured" ->
                        Decode.map2 GlideMeasured
                            (Decode.field "card" Decode.string)
                            (Decode.field "offset" (Decode.nullable Decode.float))

                    "ParkKeyed" ->
                        Decode.map ParkKeyed (Decode.field "card" Decode.string)

                    "UndoKeyed" ->
                        Decode.succeed UndoKeyed

                    "ChangeReplied" ->
                        Decode.map2 ChangeReplied (Decode.field "change" Decode.string) replyDecoder

                    "RetryTicked" ->
                        Decode.succeed RetryTicked

                    -- Recorded before Undo joined the queue.
                    "Undone" ->
                        Decode.succeed NoOp

                    "DetailsKeyed" ->
                        Decode.map DetailsKeyed (Decode.field "card" Decode.string)

                    "OptionDetailsKeyed" ->
                        Decode.map2 OptionDetailsKeyed (Decode.field "card" Decode.string) (Decode.field "option" Decode.string)

                    "TypeKeyed" ->
                        Decode.map TypeKeyed (Decode.field "card" Decode.string)

                    "TypingLeft" ->
                        Decode.map TypingLeft (Decode.field "card" Decode.string)

                    "OptionKeyed" ->
                        Decode.map2 OptionKeyed (Decode.field "card" Decode.string) (Decode.field "option" Decode.string)

                    "ChipPressed" ->
                        Decode.map ChipPressed (Decode.field "card" Decode.string)

                    "FieldFocused" ->
                        Decode.map FieldFocused (Decode.field "card" Decode.string)

                    "FieldBlurred" ->
                        Decode.map FieldBlurred (Decode.field "card" Decode.string)

                    "ReportOpened" ->
                        Decode.succeed ReportOpened

                    "ReportClosed" ->
                        Decode.succeed ReportClosed

                    "BeadOpened" ->
                        Decode.map2 BeadOpened (Decode.field "id" Decode.string) (Decode.field "project" Decode.string)

                    "BeadLoaded" ->
                        Decode.field "id" Decode.string
                            |> Decode.andThen
                                (\id ->
                                    Decode.oneOf
                                        [ Decode.map (BeadLoaded id << Ok) (Decode.field "bead" Bead.decoder)
                                        , Decode.map (BeadLoaded id << Err) (Decode.field "error" Decode.string)
                                        ]
                                )

                    "EarlierPressed" ->
                        Decode.map2 EarlierPressed (Decode.field "card" Decode.string) (Decode.field "earlier" Decode.string)

                    "EarlierLoaded" ->
                        Decode.field "card" Decode.string
                            |> Decode.andThen
                                (\card ->
                                    Decode.oneOf
                                        [ Decode.map (EarlierLoaded card << Ok) (Decode.field "earlier" Board.cardDecoder)
                                        , Decode.map (EarlierLoaded card << Err) (Decode.field "error" Decode.string)
                                        ]
                                )

                    "BeadHovered" ->
                        Decode.map3 BeadHovered
                            (Decode.field "id" Decode.string)
                            (Decode.field "project" Decode.string)
                            (Decode.field "anchor" (Decode.map2 Piece.Anchor (Decode.field "left" Decode.float) (Decode.field "bottom" Decode.float)))

                    "BeadHoverEnded" ->
                        Decode.succeed BeadHoverEnded

                    "BeadTitled" ->
                        Decode.field "id" Decode.string
                            |> Decode.andThen
                                (\id ->
                                    Decode.oneOf
                                        [ Decode.map (BeadTitled id << Ok) (Decode.field "bead" Bead.decoder)
                                        , Decode.map (BeadTitled id << Err) (Decode.field "error" Decode.string)
                                        ]
                                )

                    "BeadClosed" ->
                        Decode.succeed BeadClosed

                    "KeyListToggled" ->
                        Decode.succeed KeyListToggled

                    "KeyListClosed" ->
                        Decode.succeed KeyListClosed

                    "ReportListToggled" ->
                        Decode.succeed ReportListToggled

                    "ReportListClosed" ->
                        Decode.succeed ReportListClosed

                    "LostThreadEscapable" ->
                        Decode.map LostThreadEscapable (Decode.field "card" Decode.string)

                    "LostThreadClosed" ->
                        Decode.succeed LostThreadClosed

                    "FileOpened" ->
                        Decode.map3 FileOpened
                            (Decode.field "session" Decode.string)
                            (Decode.field "path" Decode.string)
                            (Decode.oneOf [ Decode.field "line" (Decode.nullable Decode.int), Decode.succeed Nothing ])

                    "FileLoaded" ->
                        Decode.map2 Tuple.pair (Decode.field "session" Decode.string) (Decode.field "path" Decode.string)
                            |> Decode.andThen
                                (\( session, path ) ->
                                    Decode.oneOf
                                        [ Decode.map (FileLoaded session path << Ok) (Decode.field "content" fileContentDecoder)
                                        , Decode.map (FileLoaded session path << Err) (Decode.field "error" Decode.string)

                                        -- Messages recorded before images carried a bare "text" field.
                                        , Decode.map (FileLoaded session path << Ok << Piece.FileShown) (Decode.field "text" Decode.string)
                                        ]
                                )

                    "FileClosed" ->
                        Decode.succeed FileClosed

                    "EscapePressed" ->
                        Decode.succeed EscapePressed

                    "ShiftPressed" ->
                        Decode.map ShiftPressed (Decode.field "box" Decode.string)

                    "ShiftReleased" ->
                        Decode.map ShiftReleased (Decode.field "box" Decode.string)

                    "ReportTyped" ->
                        Decode.map ReportTyped (Decode.field "text" Decode.string)

                    "ReportFilesPicked" ->
                        Decode.succeed (ReportFilesPicked [])

                    "ReportSubmitted" ->
                        Decode.succeed ReportSubmitted

                    "ReportScrolled" ->
                        Decode.map ReportScrolled (Decode.field "scroll" scrollDecoder)

                    "ReportReplied" ->
                        Decode.map2 ReportReplied (Decode.field "id" Decode.string) reportReplyDecoder

                    -- Recorded before reports were queued: the reply has no id.
                    "ReportSent" ->
                        Decode.map
                            (\result ->
                                case result of
                                    Ok id ->
                                        ReportReplied "" (Outbox.Filed id)

                                    Err why ->
                                        ReportReplied "" (Outbox.Refused why)
                            )
                            resultDecoder

                    "ReportsListed" ->
                        Decode.map ReportsListed (Decode.field "reports" (Decode.list Outbox.storedDecoder))

                    "ReportRead" ->
                        Decode.map2 ReportRead
                            (Decode.field "id" Decode.string)
                            (recordDecoder
                                (Decode.field "found" (Decode.list Decode.string)
                                    |> Decode.map (List.map (\fileName -> { name = fileName, value = Encode.null }) >> namesOnly)
                                )
                            )

                    "ReportPutBack" ->
                        Decode.map ReportPutBack (Decode.field "id" Decode.string)

                    "ReportDiscarded" ->
                        Decode.map ReportDiscarded (Decode.field "id" Decode.string)

                    "ReportLoaded" ->
                        Decode.map
                            (ReportLoaded << Result.map (\_ -> { messages = [], scroll = { x = 0, y = 0 }, model = Nothing }))
                            resultDecoder

                    "PressStarted" ->
                        Decode.succeed PressStarted

                    "PressEnded" ->
                        Decode.succeed PressEnded

                    "NotifyPressed" ->
                        Decode.succeed NotifyPressed

                    "SchedulerPressed" ->
                        Decode.map SchedulerPressed (Decode.field "on" Decode.bool)

                    "PushFound" ->
                        Decode.map PushFound (Decode.field "found" (Decode.nullable Push.foundDecoder))

                    "PushTurnedOn" ->
                        Decode.map PushTurnedOn (Decode.field "subscription" Push.subscriptionDecoder)

                    "PushTurnedOff" ->
                        Decode.map PushTurnedOff (Decode.field "subscription" Push.subscriptionDecoder)

                    "VisibilityChanged" ->
                        Decode.map (VisibilityChanged << visibilityFrom) (Decode.field "visible" Decode.bool)

                    "StartOpened" ->
                        Decode.succeed StartOpened

                    "StartClosed" ->
                        Decode.succeed StartClosed

                    "ProjectsLoaded" ->
                        Decode.map ProjectsLoaded
                            (Decode.oneOf
                                [ Decode.map Ok (Decode.field "projects" (Decode.list Decode.string))
                                , Decode.map Err (Decode.field "error" Decode.string)
                                ]
                            )

                    "StartProjectPicked" ->
                        Decode.map StartProjectPicked (Decode.field "project" Decode.string)

                    "StartModePicked" ->
                        Decode.map StartModePicked (Decode.field "mode" Decode.string)

                    "StartPromptTyped" ->
                        Decode.map StartPromptTyped (Decode.field "text" Decode.string)

                    "StartSubmitted" ->
                        Decode.succeed StartSubmitted

                    "BeadTicked" ->
                        Decode.map BeadTicked beadRefDecoder

                    "SelectionStartPressed" ->
                        Decode.succeed SelectionStartPressed

                    "NoOp" ->
                        Decode.succeed NoOp

                    _ ->
                        Decode.fail ("unknown message type " ++ name)
            )


resultDecoder : Decoder (Result String String)
resultDecoder =
    Decode.oneOf
        [ Decode.map Ok (Decode.field "ok" Decode.string)
        , Decode.map Err (Decode.field "error" Decode.string)
        ]


{-| Reads back what encodeModel wrote, with an empty history, a closed reporter
and no bead requests in flight; a page saved before bead titles reads none, and
one saved before the backlog is the board's.
-}
modelDecoder : Decoder Model
modelDecoder =
    Decode.succeed
        (\page board typed open openUnits foldedProjects foldedBacklogProjects optionDetails focused typing bead file scrollPending keyList beadTitles beadHover savedLayout queue connection reports openBriefings openWaiting pressed push shiftHeld shiftPressed screen backlog boardArrived focusedBead choosing priorities start removing ticked openMessages backlogLabels scrollAwaitsSend lost earlier messageBoxes places renameBox reportList ->
            settleWork <|
                updateSlots <|
                    layoutDrawn <|
                        withSavedQuestion removing <|
                            markCards
                                { page = page
                                , screen = screen
                                , board = board
                                , backlog = backlog
                                , layout = Maybe.withDefault Layout.empty savedLayout
                                , slots = []
                                , workSlots = []
                                , messageBoxes = messageBoxes
                                , renameBox = renameBox
                                , places = places
                                , groupKeys = Dict.empty
                                , boardTag = Nothing
                                , boardRestored = False
                                , boardArrived = boardArrived || board.seq > 0
                                , typed = typed
                                , open = open
                                , openUnits = openUnits
                                , foldedProjects = foldedProjects
                                , foldedBacklogProjects = foldedBacklogProjects
                                , backlogLabels = backlogLabels
                                , optionDetails = optionDetails
                                , earlier = earlier
                                , focused = focused
                                , focusedBead = focusedBead
                                , choosing = choosing
                                , ticked = ticked
                                , typing = typing
                                , pressed = pressed
                                , history = []
                                , restoring = Nothing
                                , notice = Nothing
                                , reporter = Nothing
                                , bead = bead
                                , beadTitles = beadTitles
                                , beadsInFlight = Set.empty
                                , beadsTried = Set.empty
                                , titleAwaited = Nothing
                                , openBriefings = openBriefings
                                , openWaiting = openWaiting
                                , openMessages = openMessages
                                , beadHover = beadHover
                                , file = file
                                , scrollPending = scrollPending
                                , scrollAwaitsSend = scrollAwaitsSend
                                , keyList = keyList
                                , reportList = reportList
                                , sync = queue
                                , reports = reports
                                , marks = Dict.empty
                                , priorities = priorities
                                , connection = connection
                                , push = push
                                , pageBuild = ""
                                , pageCommit = ""
                                , newerPage = False
                                , touch = False
                                , shiftHeld = shiftHeld
                                , shiftPressed = shiftPressed
                                , start = start
                                , removing = Nothing
                                , lost = lost
                                , connectionRecord = Nothing
                                }
        )
        |> andMap (Decode.field "page" Decode.string)
        |> andMap (Decode.field "board" Board.decoder)
        |> andMap (Decode.field "typed" (Decode.dict Decode.string))
        |> andMap
            (Decode.field "open"
                (Decode.map Set.fromList
                    (Decode.list (Decode.map2 Tuple.pair (Decode.field "card" Decode.string) (Decode.field "title" Decode.string)))
                )
            )
        |> andMap
            (Decode.oneOf
                [ Decode.field "openUnits"
                    (Decode.map Set.fromList
                        (Decode.list (Decode.map2 Tuple.pair (Decode.field "project" Decode.string) (Decode.field "unit" Decode.string)))
                    )
                , Decode.succeed Set.empty
                ]
            )
        |> andMap (foldedProjectsDecoder "foldedProjects")
        |> andMap (foldedProjectsDecoder "foldedBacklogProjects")
        |> andMap (Decode.field "optionDetails" (Decode.dict Decode.string))
        |> andMap (Decode.field "focused" (Decode.nullable Decode.string))
        |> andMap (Decode.field "typing" (Decode.nullable Decode.string))
        |> andMap (Decode.oneOf [ Decode.field "bead" (Decode.nullable beadPanelDecoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "file" (Decode.nullable filePanelDecoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "scrollPending" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "keyList" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "beadTitles" (Decode.dict Decode.string), Decode.succeed Dict.empty ])
        |> andMap (Decode.oneOf [ Decode.field "beadHover" (Decode.nullable beadHoverDecoder), Decode.succeed Nothing ])
        -- A report saved before the layout was kept has none: today's order is the deliberate fallback.
        |> andMap (Decode.oneOf [ Decode.field "layout" (Decode.map Just Layout.decoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "sync" Sync.decoder, Decode.succeed Sync.empty ])
        |> andMap (Decode.oneOf [ Decode.field "connection" Connection.decoder, Decode.succeed Connection.initial ])
        |> andMap (Decode.oneOf [ Decode.field "reports" Outbox.decoder, Decode.succeed Outbox.empty ])
        |> andMap
            (Decode.oneOf
                [ Decode.field "openBriefings"
                    (Decode.map Set.fromList
                        (Decode.list (Decode.map2 Tuple.pair (Decode.field "session" Decode.string) (Decode.field "source" Decode.string)))
                    )
                , Decode.succeed Set.empty
                ]
            )
        |> andMap (Decode.oneOf [ Decode.field "openWaiting" (Decode.map Set.fromList (Decode.list Decode.string)), Decode.succeed Set.empty ])
        |> andMap (Decode.oneOf [ Decode.field "pressed" (Decode.map Just (Decode.dict heldDecoder)), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "push" (Decode.map Just Push.foundDecoder), Decode.succeed Nothing ])
        |> andMap (boxesDecoder "shiftHeld")
        |> andMap (boxesDecoder "shiftPressed")
        |> andMap (Decode.oneOf [ Decode.field "screen" Decode.string, Decode.succeed "board" ])
        |> andMap (Decode.oneOf [ Decode.field "backlog" (Decode.map Just Backlog.decoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "boardArrived" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "focusedBead" (Decode.map Just beadRefDecoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "choosing" (Decode.map Just beadRefDecoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "priorities" Priorities.decoder, Decode.succeed Priorities.empty ])
        |> andMap (Decode.oneOf [ Decode.field "start" Start.decoder, Decode.succeed Start.empty ])
        |> andMap savedRemovingDecoder
        |> andMap (Decode.oneOf [ Decode.field "ticked" (Decode.list beadRefDecoder), Decode.succeed [] ])
        |> andMap
            (Decode.oneOf
                [ Decode.field "openMessages"
                    (Decode.map Set.fromList
                        (Decode.list (Decode.map2 Tuple.pair (Decode.field "session" Decode.string) (Decode.field "part" Decode.string)))
                    )
                , Decode.succeed Set.empty
                ]
            )
        |> andMap (Decode.oneOf [ Decode.field "backlogLabels" Decode.string, Decode.succeed "" ])
        |> andMap (Decode.oneOf [ Decode.field "scrollAwaitsSend" (Decode.map Just Decode.string), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "lost" (Decode.map Just lostDecoder), Decode.succeed Nothing ])
        |> andMap (Decode.oneOf [ Decode.field "earlier" (Decode.dict earlierDecoder), Decode.succeed Dict.empty ])
        |> andMap (Decode.oneOf [ Decode.field "messageBoxes" (Decode.list messageBoxDecoder), Decode.succeed [] ])
        |> andMap (Decode.oneOf [ Decode.field "places" (Decode.dict placeDecoder), Decode.succeed Dict.empty ])
        |> andMap (Decode.maybe (Decode.field "renameBox" renameBoxDecoder))
        |> andMap (Decode.oneOf [ Decode.field "reportList" Decode.bool, Decode.succeed False ])


{-| Nothing is written when no quote is open.
-}
encodeOpenQuotes : Dict String Piece.Earlier -> List ( String, Encode.Value )
encodeOpenQuotes quotes =
    if Dict.isEmpty quotes then
        []

    else
        [ ( "earlier", Encode.dict identity encodeEarlier quotes ) ]


encodeEarlier : Piece.Earlier -> Encode.Value
encodeEarlier content =
    case content of
        Piece.EarlierShort ->
            Encode.null

        Piece.EarlierLoading ->
            Encode.object [ ( "loading", Encode.bool True ) ]

        Piece.EarlierShown card ->
            Encode.object [ ( "card", Board.encodeCard card ) ]

        Piece.EarlierRefused why ->
            Encode.object [ ( "error", Encode.string why ) ]


earlierDecoder : Decoder Piece.Earlier
earlierDecoder =
    Decode.oneOf
        [ Decode.null Piece.EarlierShort
        , Decode.map (\_ -> Piece.EarlierLoading) (Decode.field "loading" Decode.bool)
        , Decode.map Piece.EarlierShown (Decode.field "card" Board.cardDecoder)
        , Decode.map Piece.EarlierRefused (Decode.field "error" Decode.string)
        ]


beadHoverDecoder : Decoder BeadHover
beadHoverDecoder =
    Decode.map3 BeadHover
        (Decode.field "id" Decode.string)
        (Decode.field "anchor" (Decode.map2 Piece.Anchor (Decode.field "left" Decode.float) (Decode.field "bottom" Decode.float)))
        (Decode.field "error" (Decode.nullable Decode.string))


andMap : Decoder a -> Decoder (a -> b) -> Decoder b
andMap =
    Decode.map2 (|>)


{-| Reads a filed report's messages and scroll; its other fields are ignored.
-}
reportDecoder : Decoder Report
reportDecoder =
    Decode.map3 Report
        (Decode.field "messages" (Decode.list msgDecoder))
        (Decode.field "scroll" scrollDecoder)
        (Decode.maybe (Decode.field "restoreFrom" Decode.value)
            |> Decode.andThen
                (\marker ->
                    case marker of
                        Just _ ->
                            Decode.field "restoreFrom" restoreMarkerDecoder
                                |> Decode.andThen (\() -> Decode.field "model" (Decode.map Just modelDecoder))

                        Nothing ->
                            Decode.succeed Nothing
                )
        )


restoreMarkerDecoder : Decoder ()
restoreMarkerDecoder =
    Decode.string
        |> Decode.andThen
            (\marker ->
                if marker == "model" then
                    Decode.succeed ()

                else
                    Decode.fail ("restoreFrom is \"" ++ marker ++ "\", expected \"model\"")
            )


scrollDecoder : Decoder Scroll
scrollDecoder =
    Decode.map2 Scroll (Decode.field "x" Decode.float) (Decode.field "y" Decode.float)


{-| The requests a message sets off; update turns exactly these into commands.
-}
requestsFor : Model -> Msg -> List Api.Request
requestsFor model msg =
    case msg of
        Started ->
            case model.restoring of
                Just id ->
                    [ Api.reportFetchRequest model.page id ]

                Nothing ->
                    List.filterMap (Maybe.map (changeRequest model.page)) [ Sync.toSend model.sync ]
                        ++ List.filterMap (Maybe.map (priorityRequest model.page)) [ Priorities.toSend model.priorities ]
                        ++ startRequests model.page (Start.toSend model.start)
                        ++ (if model.start.shown && Start.unlisted model.start then
                                [ Api.projectsRequest model.page ]

                            else
                                []
                           )
                        ++ [ nextBoardRequest model ]
                        ++ [ Api.backlogRequest model.page ]

        BacklogTick _ ->
            if model.restoring == Nothing then
                [ Api.backlogRequest model.page ]

            else
                []

        TabOpened screen ->
            if screen == "backlog" then
                [ Api.backlogRequest model.page ]

            else
                []

        AnswerPressed _ _ ->
            changeRequests model msg

        OptionKeyed _ _ ->
            changeRequests model msg

        LaterPressed _ ->
            changeRequests model msg

        ParkKeyed _ ->
            changeRequests model msg

        UndoKeyed ->
            changeRequests model msg

        RetryTicked ->
            changeRequests model msg
                ++ priorityRequests model msg
                ++ startRequests model.page (Tuple.second (Start.tick model.start))

        PriorityChosen _ _ ->
            priorityRequests model msg

        ChangeReplied id reply ->
            case Start.reply id reply model.start of
                Just start ->
                    startRequests model.page (Start.toSend start)
                        ++ (if needsProjects reply start then
                                [ Api.projectsRequest model.page ]

                            else
                                []
                           )

                Nothing ->
                    queuedRequests model id reply

        StartOpened ->
            [ Api.projectsRequest model.page ]

        SelectionStartPressed ->
            -- A waiting plain start is shown as it is, with its project choices.
            if model.start.wait /= Nothing && model.start.beads == Nothing && selectionOf model /= Nothing then
                [ Api.projectsRequest model.page ]

            else
                []

        StartSubmitted ->
            startRequests model.page (Tuple.second (Start.submit model.page model.start))

        BeadOpened id project ->
            [ Api.beadRequest model.page id project ]

        EarlierPressed card earlier ->
            if Dict.member card model.earlier then
                []

            else
                [ Api.earlierCardRequest model.page earlier ]

        BeadHovered id project _ ->
            if Dict.member id model.beadTitles || Set.member id model.beadsInFlight then
                []

            else
                [ Api.beadRequest model.page id project ]

        FileOpened session path _ ->
            [ Api.fileRequest model.page session path ]

        FileLoaded _ _ _ ->
            []

        FileClosed ->
            []

        DetailsKeyed _ ->
            []

        OptionDetailsKeyed _ _ ->
            []

        TypeKeyed _ ->
            []

        ChipPressed _ ->
            []

        TypingLeft _ ->
            []

        TypedChanged _ _ ->
            []

        TypedUsed _ ->
            changeRequests model msg

        TypedKeyed _ ->
            changeRequests model msg

        SendPressed _ ->
            changeRequests model msg

        MessageSubmitted _ ->
            changeRequests model msg

        MessagesDismissed _ ->
            changeRequests model msg

        RenameSubmitted ->
            changeRequests model msg

        EntryReadPressed _ ->
            changeRequests model msg

        SendKeyed _ ->
            changeRequests model msg

        ClosePressed _ ->
            changeRequests model msg

        RemoveConfirmed _ ->
            changeRequests model msg

        SchedulerPressed _ ->
            changeRequests model msg

        PushTurnedOn _ ->
            changeRequests model msg

        PushTurnedOff _ ->
            changeRequests model msg

        BoardLoaded _ _ ->
            titleRequests model msg

        BoardChanged _ _ ->
            titleRequests model msg

        BeadTitled _ _ ->
            titleRequests model msg

        BoardUnchanged ->
            []

        ReplyTimed _ ->
            []

        ReportDraggedOver ->
            []

        Tick _ ->
            boardCheck model

        VisibilityChanged Browser.Events.Visible ->
            boardCheck model

        VisibilityChanged Browser.Events.Hidden ->
            []

        DetailToggled _ _ _ ->
            []

        BriefingToggled _ _ _ ->
            []

        WaitingToggled _ _ ->
            []

        UnitToggled _ _ ->
            []

        ProjectToggled _ ->
            []

        _ ->
            []


{-| What the reply to a queued change sets off: the next change and the board.
-}
queuedRequests : Model -> String -> Sync.Reply -> List Api.Request
queuedRequests model id reply =
    case Sync.reply id reply model.board model.sync of
        Just ( _, _, next ) ->
            if reply == Sync.Failed then
                []

            else
                List.filterMap (Maybe.map (changeRequest model.page)) [ next ]
                    ++ [ nextBoardRequest model ]

        Nothing ->
            priorityRequests model (ChangeReplied id reply)


{-| Whether the reply to a start leaves the form open without its projects: a
refusal opens it, and a held start given back leaves it shown with none waiting.
-}
needsProjects : Sync.Reply -> Start.State -> Bool
needsProjects reply start =
    let
        opened : Bool
        opened =
            case reply of
                Sync.Refused _ ->
                    True

                _ ->
                    start.shown && start.wait == Nothing
    in
    opened && Start.unlisted start


startRequests : String -> Maybe Start.Pending -> List Api.Request
startRequests page start =
    start
        |> Maybe.map (\s -> [ Api.startRequest page s.id { project = s.project, mode = s.mode, prompt = Start.firstPrompt s } ])
        |> Maybe.withDefault []


{-| The title request the page makes once the message is applied.
-}
titleRequests : Model -> Msg -> List Api.Request
titleRequests model msg =
    let
        taken : Model
        taken =
            takeReply msg model
    in
    titleToAsk taken
        |> Maybe.map (\( id, project ) -> [ Api.beadRequest taken.page id project ])
        |> Maybe.withDefault []


{-| The page's check for news of the board, which a page restoring a report
does not make.
-}
boardCheck : Model -> List Api.Request
boardCheck model =
    if model.restoring == Nothing then
        [ nextBoardRequest model ]

    else
        []


{-| Asks for the changes since the board the page holds, or for the board.
-}
nextBoardRequest : Model -> Api.Request
nextBoardRequest model =
    Api.boardRequest model.page model.board.seq model.boardTag


changeRequests : Model -> Msg -> List Api.Request
changeRequests model msg =
    changeOf (discardRestored msg model) msg
        |> Maybe.andThen Tuple.second
        |> Maybe.map (changeRequest model.page >> List.singleton)
        |> Maybe.withDefault []


typedIn : Model -> String -> String
typedIn model card =
    Maybe.withDefault "" (Dict.get card model.typed)


commandsFor : Model -> Msg -> Cmd Msg
commandsFor model msg =
    requestsFor model msg
        |> List.map (send model msg)
        |> Cmd.batch


send : Model -> Msg -> Api.Request -> Cmd Msg
send model msg request =
    -- Many messages ask for the board, so a check is told by its address.
    if String.startsWith (Api.boardRequest model.page 0 Nothing).url request.url then
        sendCheck request

    else
        let
            -- A change's request names it, whichever message sent it, and more
            -- than one message asks for the projects. The backlog's read goes
            -- out beside the board's, under the same message.
            expect : Http.Expect Msg
            expect =
                if request == Api.projectsRequest model.page then
                    expectProjects

                else
                    request.headers
                        |> List.filter (Tuple.first >> (==) "Docket-Change")
                        |> List.head
                        |> Maybe.map (Tuple.second >> expectChange)
                        |> Maybe.withDefault
                            (if request.url == (Api.backlogRequest model.page).url then
                                Http.expectStringResponse BacklogLoaded Api.backlogResult

                             else
                                expectOfMsg model msg
                            )
        in
        sendExpecting expect request


{-| What reads the reply to a request that only its message tells apart. The
reply to one that has no line here is ignored.
-}
expectOfMsg : Model -> Msg -> Http.Expect Msg
expectOfMsg model msg =
    let
        ignored : Http.Expect Msg
        ignored =
            Http.expectWhatever (\_ -> NoOp)
    in
    case msg of
        Started ->
            case model.restoring of
                Just id ->
                    Http.expectStringResponse ReportLoaded (reportResult id)

                Nothing ->
                    ignored

        BeadOpened id _ ->
            Http.expectStringResponse (BeadLoaded id) Api.beadResult

        BeadHovered id _ _ ->
            expectTitle id

        EarlierPressed card _ ->
            Http.expectStringResponse (EarlierLoaded card) Api.earlierCardResult

        FileOpened session path _ ->
            Http.expectStringResponse (FileLoaded session path) Api.fileResult

        _ ->
            ignored


expectTitle : String -> Http.Expect Msg
expectTitle id =
    Http.expectStringResponse (BeadTitled id) Api.beadResult


sendExpecting : Http.Expect Msg -> Api.Request -> Cmd Msg
sendExpecting expect request =
    Http.request
        { method = request.method
        , headers = List.map (\( k, v ) -> Http.header k v) request.headers
        , url = request.url
        , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
        , expect = expect
        , timeout = request.timeout
        , tracker = Nothing
        }


expectProjects : Http.Expect Msg
expectProjects =
    Http.expectStringResponse ProjectsLoaded Api.projectsResult


expectChange : String -> Http.Expect Msg
expectChange id =
    Http.expectStringResponse (Result.withDefault Sync.Failed >> ChangeReplied id) (Api.changeResult >> Ok)


{-| Sends a check of the board, timed by the clock just before and after it.
-}
sendCheck : Api.Request -> Cmd Msg
sendCheck request =
    Task.map3 (\sent reply ended -> CheckTimed { sent = sent, ended = ended } reply)
        Time.now
        (Http.task
            { method = request.method
            , headers = List.map (\( k, v ) -> Http.header k v) request.headers
            , url = request.url
            , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
            , resolver = Http.stringResolver (boardResponse >> Ok)
            , timeout = request.timeout
            }
        )
        Time.now
        |> Task.perform identity


{-| A tag is kept only when it is a quoted 16 hex digit ETag, the form the
server sends; anything else (such as `*` or a tag with a newline) is dropped.
-}
validTag : String -> Maybe String
validTag tag =
    let
        digits : String
        digits =
            String.dropLeft 1 (String.dropRight 1 tag)
    in
    if String.length tag == 18 && String.startsWith "\"" tag && String.endsWith "\"" tag && String.all isLowerHex digits then
        Just tag

    else
        Nothing


isLowerHex : Char -> Bool
isLowerHex c =
    Char.isDigit c || (c >= 'a' && c <= 'f')


{-| Reads the board's answer: a 304 is BoardUnchanged, a 200 the whole board
(BoardLoaded) or the changes to it (BoardChanged), as the reply marks itself,
with the ETag it came with (header names are lowercased by elm/http). A 200 or
304 that names the page served comes wrapped in PageServed.
-}
boardResponse : Http.Response String -> Msg
boardResponse response =
    case response of
        Http.GoodStatus_ metadata body ->
            case Decode.decodeString boardReplyDecoder body of
                Ok toMsg ->
                    toMsg (Dict.get "etag" metadata.headers |> Maybe.andThen validTag)
                        |> namingPage metadata

                Err e ->
                    BoardLoaded Nothing (Err (Http.BadBody (Decode.errorToString e)))

        Http.BadStatus_ metadata _ ->
            if metadata.statusCode == 304 then
                namingPage metadata BoardUnchanged

            else
                BoardLoaded Nothing (Err (Http.BadStatus metadata.statusCode))

        Http.BadUrl_ url ->
            BoardLoaded Nothing (Err (Http.BadUrl url))

        Http.Timeout_ ->
            BoardLoaded Nothing (Err Http.Timeout)

        Http.NetworkError_ ->
            BoardLoaded Nothing (Err Http.NetworkError)


namingPage : Http.Metadata -> Msg -> Msg
namingPage metadata msg =
    Dict.get "docket-page-build" metadata.headers
        |> Maybe.map (\id -> PageServed id msg)
        |> Maybe.withDefault msg


{-| The message a board reply makes once given its tag.
-}
boardReplyDecoder : Decoder (Maybe String -> Msg)
boardReplyDecoder =
    Decode.map2
        (\whole board tag ->
            if whole == Just True then
                BoardLoaded tag (Ok board)

            else
                BoardChanged tag board
        )
        (Decode.maybe (Decode.field "whole" Decode.bool))
        Board.decoder


visibilityFrom : Bool -> Browser.Events.Visibility
visibilityFrom visible =
    if visible then
        Browser.Events.Visible

    else
        Browser.Events.Hidden


recordedTagDecoder : Decoder (Maybe String)
recordedTagDecoder =
    Decode.maybe (Decode.field "tag" Decode.string) |> Decode.map (Maybe.andThen validTag)


{-| Text for a decode error built from its path and failure messages only,
so the decoded value (which can be a whole report) is never printed.
-}
decodeErrorText : Decode.Error -> String
decodeErrorText error =
    errorTextFrom [ Just error ] ""


{-| Adds the text of each pending error, in order; `Nothing` is the "; " between
two alternatives of a `OneOf`.
-}
errorTextFrom : List (Maybe Decode.Error) -> String -> String
errorTextFrom pending written =
    case pending of
        [] ->
            written

        Nothing :: rest ->
            errorTextFrom rest (written ++ "; ")

        (Just (Decode.Field name inner)) :: rest ->
            errorTextFrom (Just inner :: rest) (written ++ "." ++ name)

        (Just (Decode.Index i inner)) :: rest ->
            errorTextFrom (Just inner :: rest) (written ++ "[" ++ String.fromInt i ++ "]")

        (Just (Decode.Failure message _)) :: rest ->
            errorTextFrom rest (written ++ ": " ++ message)

        (Just (Decode.OneOf errors)) :: rest ->
            errorTextFrom (List.intersperse Nothing (List.map Just errors) ++ rest) written


reportResult : String -> Http.Response String -> Result String Report
reportResult id response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString reportDecoder body
                |> Result.mapError (\e -> "Report " ++ id ++ " is not valid: " ++ decodeErrorText e)

        Http.BadStatus_ metadata _ ->
            if metadata.statusCode == 404 then
                Err ("No report " ++ id)

            else
                Err ("Cannot load report " ++ id ++ " (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Cannot load report " ++ id ++ ": bad url " ++ url)

        Http.Timeout_ ->
            Err ("Cannot load report " ++ id ++ ": the server did not answer in time")

        Http.NetworkError_ ->
            Err ("Cannot load report " ++ id ++ ": cannot reach the server")


document : Model -> Browser.Document Msg
document model =
    { title =
        if model.screen == "style-guide" then
            "docket"

        else
            Title.fromBoard (drawnBoard model)
    , body = [ view model, viewLost model.lost ]
    }


{-| The dialog of a lost thread; an empty node while none is open. It stands
beside the page, which takes no focus or click while it is open.
-}
viewLost : Maybe LostThread -> Html Msg
viewLost held =
    case held of
        Just lost ->
            Piece.lostThread { question = lost.question, typed = lost.typed, sent = lost.sent, onClose = LostThreadClosed }

        Nothing ->
            text ""


view : Model -> Html Msg
view model =
    if model.screen == "style-guide" then
        Guide.view NoOp

    else
        viewApp model


{-| What the tabs share, over the screen's own content.
-}
viewApp : Model -> Html Msg
viewApp model =
    div (choiceKeyGuard model ++ inertBehind model.lost)
        (viewReporter model
            :: viewBeadPanel model.bead
            :: viewBeadTitle model
            :: viewFilePanel model.file
            :: viewSync model
            :: viewBar model
            :: viewMasthead model
            :: viewScreen model
        )


{-| Keeps the page behind the dialog of a lost thread from taking the browser's
focus, and with it Enter and Space, or a click.
-}
inertBehind : Maybe LostThread -> List (Html.Attribute Msg)
inertBehind lost =
    if lost == Nothing then
        []

    else
        [ Html.Attributes.attribute "inert" "" ]


{-| While choices are open, stops Enter and Space outside fields from also
pressing the button or link that has the browser's focus, which would open the
choices again after the key closed them.
-}
choiceKeyGuard : Model -> List (Html.Attribute Msg)
choiceKeyGuard model =
    if model.screen == "backlog" && model.choosing /= Nothing then
        [ Html.Events.preventDefaultOn "keydown"
            (outsideFields
                |> Decode.andThen (\() -> Decode.field "key" Decode.string)
                |> Decode.andThen
                    (\pressed ->
                        if pressed == "Enter" || pressed == " " then
                            Decode.succeed ( NoOp, True )

                        else
                            Decode.fail "the key presses nothing"
                    )
            )
        ]

    else
        []


viewScreen : Model -> List (Html Msg)
viewScreen model =
    case model.screen of
        "backlog" ->
            viewBacklog model

        "work" ->
            [ viewWork model ]

        "feed" ->
            [ viewFeed model ]

        _ ->
            viewBoard model


viewBoard : Model -> List (Html Msg)
viewBoard model =
    if model.restoring == Nothing then
        [ Piece.lanes (orEmptyNodes (inSlots model.slots (List.map (\( project, entries ) -> ( project, viewProject model ( project, entries ) )) (shownLanes model)))) ]

    else
        []


viewBacklog : Model -> List (Html Msg)
viewBacklog model =
    if List.isEmpty (projectsOf model.backlog) then
        [ viewScheduler model ]

    else
        let
            searched : List ( Backlog.Project, Backlog.Found )
            searched =
                searchedProjects model

            nothing : List (Html Msg)
            nothing =
                if searching model && List.all (\( _, found ) -> found.matches == 0) searched then
                    [ Piece.nothingFound (String.trim model.backlogLabels) ]

                else
                    []
        in
        Piece.findField { words = model.backlogLabels, onType = BacklogLabelsTyped }
            :: Piece.selectionButton { count = List.length model.ticked, onStart = SelectionStartPressed }
            :: viewScheduler model
            :: List.map (viewBacklogProject model) searched
            ++ nothing


{-| The unread entries of the feed; nothing before the page has a board.
-}
viewFeed : Model -> Html Msg
viewFeed model =
    if model.boardArrived then
        Piece.feed
            (Sync.unreadEntries model.board.feed model.sync
                |> List.map
                    (\entry ->
                        ( entry.id
                        , lazyFeedEntry
                            model.board.prefixes
                            (Connection.timeOrDate model.connection entry.at)
                            (Sync.feedRefusal entry.id model.sync)
                            entry
                        )
                    )
            )

    else
        text ""


lazyFeedEntry : List String -> String -> Maybe String -> Board.Entry -> Html Msg
lazyFeedEntry =
    Html.Lazy.lazy4 (\prefixes time refused entry -> viewFeedEntry prefixes time refused entry)


viewFeedEntry : List String -> String -> Maybe String -> Board.Entry -> Html Msg
viewFeedEntry prefixes time refused entry =
    Piece.feedEntry
        { links =
            { prefixes = prefixes
            , onBead = \id -> BeadOpened id entry.project
            , onBeadHover = \id anchor -> BeadHovered id entry.project anchor
            , onBeadLeave = BeadHoverEnded
            , project = entry.project
            , onFile = \_ _ -> NoOp
            , linkFiles = False
            }
        , title = entry.title
        , titleDoc = entry.titleDoc
        , session =
            if entry.name == "" then
                String.left 8 entry.session

            else
                entry.name
        , project = entry.projectName
        , time = time
        , doc = entry.doc
        , refused = refused
        , onRead = EntryReadPressed entry.id
        }


{-| The scheduler's switch, as the owner's newest press the board does not show
says, else as the board does; nothing before the page has a board.
-}
viewScheduler : Model -> Html Msg
viewScheduler model =
    if model.boardArrived then
        let
            switching : { on : Maybe Bool, unsent : Bool }
            switching =
                Sync.switching model.sync
        in
        Piece.schedulerSwitch
            { on = Maybe.withDefault model.board.schedulerOn switching.on
            , unsent = switching.unsent
            , refused = Sync.switchRefusal model.sync
            , onPress = SchedulerPressed
            }

    else
        text ""


viewBacklogProject : Model -> ( Backlog.Project, Backlog.Found ) -> Html Msg
viewBacklogProject model ( project, found ) =
    let
        ref : String -> Backlog.Ref
        ref id =
            { project = project.project, id = id }
    in
    Piece.backlogProject
        { name = project.name
        , beads = found.beads
        , above = found.above
        , searching = searching model
        , error = project.error
        , readyError = project.readyError
        , cannotStartOutside = startFolderRefusing model.backlog project
        , count =
            if searching model && project.error == Nothing then
                Backlog.matchText found.matches (List.length project.beads)

            else
                Backlog.countText project
        , folded = Set.member project.project model.foldedBacklogProjects
        , onToggle = BacklogProjectToggled project.project
        , rowId = ref >> beadRowId
        , marksOf = ref >> beadMarks model
        , tickOf = ref >> beadTick model project
        , onTick = ref >> BeadTicked
        , onBead = \id -> BeadOpened id project.project
        , onBeadHover = \id anchor -> BeadHovered id project.project anchor
        , onBeadLeave = BeadHoverEnded
        , onFocus = ref >> BeadFocused
        , onOpenChoices = ref >> ChoicesOpened
        , onChoose = ref >> PriorityChosen
        , sessionOf = sessionOf model project.name
        }


{-| The button a bead's line names its session with, if it has one.
-}
sessionOf : Model -> String -> String -> Maybe { label : String, onPress : Msg }
sessionOf model projectName bead =
    WorkTree.sessionOn (drawnBoard model) projectName bead
        |> Maybe.map (\on -> { label = on.label, onPress = WorkSessionPressed projectName on.session })


{-| The element id of a session's line under a project on the Work tab.
-}
workLineId : String -> String -> String
workLineId projectName session =
    "work-line/" ++ projectName ++ "/" ++ session


{-| The folder a project would have to be in to take a start, when it takes none
and docket has such a folder.
-}
startFolderRefusing : Maybe Backlog -> Backlog.Project -> Maybe String
startFolderRefusing answered project =
    answered
        |> Maybe.map .workspace
        |> Maybe.andThen
            (\workspace ->
                if project.startAs == Nothing && workspace /= "" then
                    Just (workspace ++ "/")

                else
                    Nothing
            )


{-| A bead can be ticked in a project that takes a start, while no bead of
another project is ticked. A ticked one can always be unticked. One whose id may
not be sent can never be ticked.
-}
beadTick : Model -> Backlog.Project -> Backlog.Ref -> Piece.BeadTick
beadTick model project bead =
    let
        ticked : Bool
        ticked =
            List.member bead model.ticked

        unsendable : Bool
        unsendable =
            not (Start.canSend bead.id)
    in
    { ticked = ticked
    , disabled =
        unsendable
            || (not ticked
                    && (project.startAs == Nothing || List.any (.project >> (/=) bead.project) model.ticked)
               )
    , unsendable = unsendable
    }


beadMarks : Model -> Backlog.Ref -> Piece.BeadMarks
beadMarks model bead =
    { focused = model.focusedBead == Just bead
    , choosing = model.choosing == Just bead
    , unsent = Priorities.unsent bead model.priorities
    , refused = Priorities.refusal bead model.priorities
    }


{-| The backlog's projects, none before its first answer.
-}
projectsOf : Maybe Backlog -> List Backlog.Project
projectsOf answered =
    Maybe.withDefault [] (Maybe.map .projects answered)


{-| How many beads of every project are ready, epics included.
-}
readyCount : Backlog -> Int
readyCount backlog =
    backlog.projects
        |> List.concatMap .beads
        |> List.filter .ready
        |> List.length


{-| The unsent changes of both queues and the connection's sentence in one line;
an empty node when there is neither, so that the line's coming and going leaves
the rest of the page in place.
-}
viewSync : Model -> Html Msg
viewSync model =
    let
        unsent : { count : Int, wait : Maybe Int }
        unsent =
            unsentChanges model
    in
    case List.filterMap identity [ Sync.sentence unsent, Connection.line model.connection ] of
        [] ->
            text ""

        sentences ->
            Piece.syncLine
                { message = String.join " " sentences
                , onReload =
                    if unsent.wait /= Nothing || Connection.line model.connection /= Nothing then
                        Just ReloadPressed

                    else
                        Nothing
                }


{-| The changes of both queues not yet taken, and the shorter of their waits.
-}
unsentChanges : Model -> { count : Int, wait : Maybe Int }
unsentChanges model =
    let
        threads : { count : Int, wait : Maybe Int }
        threads =
            Sync.progress model.sync

        priorities : { count : Int, wait : Maybe Int }
        priorities =
            Priorities.progress model.priorities
    in
    { count = threads.count + priorities.count
    , wait = List.minimum (List.filterMap identity [ threads.wait, priorities.wait ])
    }


{-| What stays at the top of the window on every tab.
-}
viewBar : Model -> Html Msg
viewBar model =
    Piece.bar
        { tabs =
            Piece.tabs
                { current = model.screen
                , waiting = Maybe.map (\counts -> counts.open + counts.parked) (mastheadCounts model)
                , blocked = Board.blockedCount (drawnBoard model)
                , idle = Board.idleCount (drawnBoard model)
                , ready = Maybe.map readyCount model.backlog
                , unread = List.length (Sync.unreadEntries model.board.feed model.sync)
                , onOpen = TabOpened
                }
        , hint = model.typing == Nothing && model.reporter == Nothing
        , start = Piece.startButton { unsent = model.start.wait /= Nothing && not model.start.shown, onOpen = StartOpened }
        , onReport = ReportOpened
        , reports =
            Piece.reportsButton
                { unhandled = List.length (List.filter (.bead >> (==) "") model.board.reports)
                , onPress = ReportListToggled
                }
        }


{-| The stack counts over the threads, with the page's word on notifications
where docket and the browser both can; nothing on the other tabs.
-}
viewMasthead : Model -> Html Msg
viewMasthead model =
    if model.screen /= "board" then
        text ""

    else
        case Maybe.map2 (notifyingOf model) model.board.notifications model.push of
            Just notifying ->
                Piece.notifyingMasthead (mastheadCounts model) notifying

            Nothing ->
                Piece.masthead (mastheadCounts model)


notifyingOf : Model -> Board.Notifications -> Push.Found -> Piece.Notifying Msg
notifyingOf model held found =
    if found.blocked then
        Piece.Blocked

    else
        Piece.Offered
            { on = notificationsOn model held found
            , refused = Sync.notifyRefusal model.sync
            , onPress = NotifyPressed
            }


{-| The masthead's counts, none while a report restores.
-}
mastheadCounts : Model -> Maybe { stacks : Int, open : Int, answered : Int, parked : Int }
mastheadCounts model =
    if model.restoring == Nothing then
        Just (countShown (drawnBoard model).sessions)

    else
        Nothing


{-| The stacks with a shown card, and their shown cards by status.
-}
countShown : List Session -> { stacks : Int, open : Int, answered : Int, parked : Int }
countShown sessions =
    let
        counted : List (List Card)
        counted =
            List.map (\s -> List.filter (not << Board.isGone) s.cards) sessions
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


viewWork : Model -> Html Msg
viewWork model =
    let
        tree : List WorkTree.Project
        tree =
            workTree model
    in
    if not (List.isEmpty tree) then
        let
            board : Board
            board =
                drawnBoard model
        in
        Piece.work
            { projects =
                orEmptyNodes
                    (inSlots model.workSlots
                        (List.indexedMap (\order project -> ( project.name, viewWorkProject model board order project )) tree)
                    )
            }

    else if model.boardArrived then
        Piece.noAgents

    else
        text ""


{-| The project's piece, placed `order`th by CSS, with its lines in their slots.
-}
viewWorkProject : Model -> Board -> Int -> WorkTree.Project -> List Slots.Slot -> Html Msg
viewWorkProject model board order project slots =
    placed order
        (Piece.workProject
            { name = project.name
            , units = List.concatMap .units project.sessions
            , folded = Set.member project.name model.foldedProjects
            , waiting = List.sum (List.map .waiting project.sessions)
            , inTerminal = List.any .inTerminal project.sessions
            , idle = List.any (\node -> node.idle /= Nothing) project.sessions
            , onToggle = ProjectToggled project.name
            , sessions =
                orEmptyNodes
                    (inSlots slots
                        (List.indexedMap
                            (\index node ->
                                ( lineName model.messageBoxes node
                                , \_ -> placed index (viewWorkSession model board project.name node)
                                )
                            )
                            project.sessions
                        )
                    )
            }
        )


{-| The piece at this place among its siblings, wherever the page holds it.
-}
placed : Int -> Html Msg -> Html Msg
placed order piece =
    div [ style "order" (String.fromInt order) ] [ piece ]


{-| What stands under a session's Work line: that it was removed there, then what
`held`, the board's session the line shows, has: its messages when it is idle,
what closing its tab shows, and Remove when the line offers it.
-}
viewAbout : Model -> Board -> WorkTree.SessionNode -> Maybe Session -> List ( String, Html Msg )
viewAbout model board node held =
    let
        removed : Html Msg
        removed =
            case node.removal of
                Just removal ->
                    Piece.removedLine { name = removal.name, unsent = removal.unsent, refused = removal.refused }

                Nothing ->
                    text ""

        idleMessages : Html Msg
        idleMessages =
            Maybe.map2 (\session idle -> Piece.workIdle (workLinks model session) (lastMessagesOf model idle)) held node.idle
                |> Maybe.withDefault (text "")

        close : List ( String, Html Msg )
        close =
            held
                |> Maybe.map (closeOf model)
                |> Maybe.withDefault { onClose = Nothing, unsent = False, refused = Nothing }
                |> Piece.viewClose

        remove : Html Msg
        remove =
            case held of
                Just session ->
                    if WorkTree.offersRemove board node.id then
                        Piece.viewRemove node.label (removeOf model session)

                    else
                        text ""

                Nothing ->
                    text ""
    in
    -- Keyed, with a slot for every part and an empty node for one not shown, so
    -- that a focused or pressed Remove never turns into Close tab.
    ( "removed", removed ) :: ( "messages", idleMessages ) :: close ++ [ ( "remove", remove ) ]


{-| Where a press in the messages under a session's Work line goes: a bead opens
in the session's project, a file for the session.
-}
workLinks : Model -> Session -> Piece.Links Msg
workLinks model session =
    { prefixes = model.board.prefixes
    , onBead = \id -> BeadOpened id session.project
    , onBeadHover = \id anchor -> BeadHovered id session.project anchor
    , onBeadLeave = BeadHoverEnded
    , project = session.project
    , onFile = FileOpened session.session
    , linkFiles = True
    }


{-| Since when the session's run has been flagged idle after its nudge; Nothing
for a session that is not idle or has no such run.
-}
stuckSince : List Board.Run -> Session -> Maybe Time.Posix
stuckSince runs session =
    if session.idleSince == Nothing then
        Nothing

    else
        runs
            |> List.filter (\run -> Just run.epic == session.scheduledFor)
            |> List.filterMap .stuckAt
            |> List.head


{-| What the Work line says of a run stuck since that instant.
-}
stuckWords : Connection.State -> Time.Posix -> String
stuckWords connection at =
    "stuck: idle since " ++ Connection.timeSince connection at ++ " after a nudge"


viewWorkSession : Model -> Board -> String -> WorkTree.SessionNode -> Html Msg
viewWorkSession model board projectName node =
    let
        -- Nothing while the line's removal is pending or taken, so that only
        -- the Removed line stands under it.
        held : Maybe Session
        held =
            if Maybe.map .refused node.removal == Just Nothing then
                Nothing

            else
                List.head (List.filter (\s -> s.session == node.id) board.sessions)

        idleStatus : Maybe String
        idleStatus =
            node.idle
                |> Maybe.andThen .idleSince
                |> Maybe.map (\since -> "idle since " ++ Connection.timeSince model.connection since)

        stuckStatus : Maybe String
        stuckStatus =
            held
                |> Maybe.andThen (stuckSince board.schedulerRuns)
                |> Maybe.map (stuckWords model.connection)

        -- The flag stands in the place of "idle since", or after the status of
        -- a line that does not say it.
        ( status, draw ) =
            case ( idleStatus, stuckStatus ) of
                ( Just _, Just stuck ) ->
                    ( stuck, Piece.renamableWorkSession )

                ( Nothing, Just stuck ) ->
                    ( node.status, \attributes -> Piece.flaggedWorkSession attributes stuck )

                _ ->
                    ( Maybe.withDefault node.status idleStatus, Piece.renamableWorkSession )
    in
    draw [ Html.Attributes.id (workLineId projectName node.id) ]
        (namingOf model { session = node.id, project = projectName } node.label)
        { label = node.label
        , status = status
        , marked = node.idle /= Nothing || node.inTerminal
        , about = viewAbout model board node held
        , note = Maybe.andThen Board.landingNote held
        , withoutDocket = node.withoutDocket
        , waiting = node.waiting
        , onMessage =
            if node.takesMessages then
                Just (MessagePressed node.id projectName)

            else
                Nothing
        , messages = List.map viewSessionMessage node.messages
        , box = Maybe.map (viewMessageBox model node.label) node.box
        , units =
            List.map
                (\u ->
                    Piece.unit
                        { open = Set.member ( projectName, u.unit ) model.openUnits
                        , onToggle = UnitToggled projectName u.unit
                        , prefixes = model.board.prefixes
                        , onBead = \id -> BeadOpened id projectName
                        , onBeadHover = \id anchor -> BeadHovered id projectName anchor
                        , onBeadLeave = BeadHoverEnded
                        , connection = model.connection
                        }
                        u
                )
                node.units
        }


viewMessageBox : Model -> String -> WorkTree.Box -> Html Msg
viewMessageBox model label box =
    Piece.messageBox
        { key = box.key
        , label = label
        , text = box.text
        , onType = MessageTyped box.key
        , onSend = MessageSubmitted box.key
        , onCancel = MessageCancelled box.key
        , shift = shiftKey model box.key
        }


viewSessionMessage : Sync.SessionMessage -> Html Msg
viewSessionMessage message =
    let
        bare : { text : String, state : Maybe String, unsent : Bool, refused : Maybe String, onDismiss : Maybe Msg }
        bare =
            { text = message.text, state = Nothing, unsent = False, refused = Nothing, onDismiss = Nothing }

        gone : String -> Maybe String -> Html Msg
        gone state why =
            Piece.sessionMessage { bare | state = Just state, refused = why, onDismiss = Just (MessagesDismissed message.session) }
    in
    case message.state of
        Sync.NotPickedUp ->
            Piece.sessionMessage { bare | state = Just "not picked up yet" }

        Sync.EndedBefore why ->
            gone "not picked up, the session has ended" why

        Sync.ReplacedBefore why ->
            gone "not picked up, the session was replaced" why

        Sync.MessageUnsent ->
            Piece.sessionMessage { bare | unsent = True }

        Sync.MessageRefused change why ->
            Piece.sessionMessage { bare | refused = Just why, onDismiss = Just (RefusedMessageDismissed change) }


viewReporter : Model -> Html Msg
viewReporter model =
    -- Each part keeps its place, an empty node standing in for an absent one:
    -- a box redrawn because the notice came would lose the owner's cursor.
    div []
        [ if model.reporter == Nothing then
            viewUnsent model

          else
            text ""
        , Maybe.map Piece.notice model.notice |> Maybe.withDefault (text "")
        , Maybe.map (viewReportBox (shiftKey model reportBoxKey) (viewUnsent model)) model.reporter |> Maybe.withDefault (text "")
        , if model.keyList then
            viewKeyList model.screen

          else
            text ""
        , if model.newerPage then
            Piece.reloadBar { onReload = ReloadPressed }

          else
            text ""
        , viewStart model.start
        , if model.reportList then
            viewReportList model

          else
            text ""
        ]


{-| The list of the reports not closed, newest first by number.
-}
viewReportList : Model -> Html Msg
viewReportList model =
    let
        ( unhandled, inBead ) =
            model.board.reports
                |> List.sortBy (.id >> reportNumber >> negate)
                |> List.partition (.bead >> (==) "")
    in
    Piece.reportList
        { unhandled = List.map (reportLine model) unhandled
        , inBead = List.map (reportLine model) inBead
        , links =
            { prefixes = model.board.prefixes
            , onBead = \id -> BeadOpened id ""
            , onBeadHover = \id anchor -> BeadHovered id "" anchor
            , onBeadLeave = BeadHoverEnded
            , project = ""
            , onFile = \_ _ -> NoOp
            , linkFiles = False
            }
        , onClose = ReportListClosed
        }


{-| The number of a report's id, as 62 of "r62".
-}
reportNumber : String -> Int
reportNumber id =
    Maybe.withDefault 0 (String.toInt (String.dropLeft 1 id))


reportLine : Model -> Board.ListedReport -> Piece.ReportLine
reportLine model report =
    { id = report.id
    , at = report.at |> Maybe.map (Connection.timeOrDate model.connection)
    , text = report.text
    , files = report.files
    , bead =
        if report.bead == "" then
            Nothing

        else
            Just (reportedBead model.backlog report.bead)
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


{-| The list of the keys that work on the screen.
-}
viewKeyList : String -> Html Msg
viewKeyList screen =
    if screen /= "board" then
        Piece.threadlessKeyList { onClose = KeyListClosed, beads = screen == "backlog" }

    else
        Piece.keyList { onClose = KeyListClosed }


{-| The start form; an empty node while it is hidden.
-}
viewStart : Start.State -> Html Msg
viewStart start =
    if start.shown then
        Piece.startBox
            { projects = start.projects
            , project = start.project
            , mode = start.mode
            , prompt = start.prompt
            , beads = start.beads
            , waiting = start.wait /= Nothing
            , refused =
                if start.blank then
                    Just "a first prompt is needed"

                else
                    start.refused
            , held = List.map (\refusal -> { project = refusal.start.project, why = refusal.why }) start.held
            , onProject = StartProjectPicked
            , onMode = StartModePicked
            , onPrompt = StartPromptTyped
            , onSubmit = StartSubmitted
            , onClose = StartClosed
            }

    else
        text ""


{-| The list of unsent reports; an empty node when there is none.
-}
viewUnsent : Model -> Html Msg
viewUnsent model =
    case Outbox.entries model.reports of
        [] ->
            text ""

        reports ->
            Piece.unsentReports
                (List.map
                    (\report ->
                        { name = reportName report.text report.files
                        , state = reportState report.refused report.waiting
                        , actions =
                            Maybe.map
                                (\_ ->
                                    { boxHolds = boxHolds model
                                    , onPutBack = ReportPutBack report.id
                                    , onDiscard = ReportDiscarded report.id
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


viewBeadTitle : Model -> Html Msg
viewBeadTitle model =
    case model.beadHover of
        Just hover ->
            case ( hover.error, Dict.get hover.id model.beadTitles ) of
                ( Just error, _ ) ->
                    Piece.beadTitle { anchor = Just hover.anchor, content = Piece.TitleFailed error }

                ( Nothing, Just title ) ->
                    Piece.beadTitle { anchor = Just hover.anchor, content = Piece.TitleShown title }

                ( Nothing, Nothing ) ->
                    text ""

        Nothing ->
            text ""


{-| Keeps the title of a bead read, or notes why the pointed-at link has none.
-}
keepBeadTitle : String -> Result String Bead -> Model -> Model
keepBeadTitle id result model =
    case result of
        Ok bead ->
            if bead.id == id then
                { model | beadTitles = Dict.insert id bead.title model.beadTitles }

            else
                model

        Err error ->
            { model | beadHover = Maybe.map (failHover id error) model.beadHover }


failHover : String -> String -> BeadHover -> BeadHover
failHover id error hover =
    if hover.id == id then
        { hover | error = Just error }

    else
        hover


viewBeadPanel : Maybe BeadPanel -> Html Msg
viewBeadPanel panel =
    case panel of
        Just open ->
            Piece.beadPanel { id = open.id, content = open.content, onClose = BeadClosed }

        Nothing ->
            text ""


viewFilePanel : Maybe FilePanel -> Html Msg
viewFilePanel panel =
    case panel of
        Just open ->
            Piece.filePanel { path = open.path, content = open.content, line = open.line, onClose = FileClosed }

        Nothing ->
            text ""


viewReportBox : Maybe (Piece.ShiftKey Msg) -> Html Msg -> Reporter -> Html Msg
viewReportBox shift unsent reporter =
    Piece.reportBox
        { text = reporter.text
        , files = List.map .name reporter.files
        , unsent = unsent
        , onType = ReportTyped
        , onFiles = ReportFilesPicked
        , onDragOver = ReportDraggedOver
        , onSubmit = ReportSubmitted
        , onCancel = ReportClosed
        , shift = shift
        }


{-| Clears focus, typing and typed text when the focused card is now withdrawn,
and focus and typing when the card typed in is now sent, which only another page
can have done: this page's own Send ends the typing.
-}
dropGoneFocus : Board -> Model -> Model
dropGoneFocus board model =
    let
        is : Status -> String -> Bool
        is status id =
            List.any (\c -> c.id == id && c.status == status) (cardsOf board)
    in
    if Maybe.map (is Sent) model.typing == Just True then
        { model | focused = Nothing, typing = Nothing, lost = lostThread True model }

    else
        dropFocusIf (is Withdrawn) model


{-| The same when a whole board does not hold the focused card at all, as it
leaves withdrawn cards out. Not for changes, which leave out what did not change.
-}
dropMissingFocus : Board -> Model -> Model
dropMissingFocus board model =
    dropFocusIf (\id -> not (List.any (\c -> c.id == id) (cardsOf board))) model


{-| Clears focus, typing and the focused card's typed text when its id matches,
and opens the dialog when the owner was typing in it.
-}
dropFocusIf : (String -> Bool) -> Model -> Model
dropFocusIf gone model =
    case model.focused of
        Just id ->
            if gone id then
                { model | focused = Nothing, typing = Nothing, typed = Dict.remove id model.typed, lost = lostThread False model }

            else
                model

        Nothing ->
            model


{-| The dialog for the card being typed in, which goes now; the one already open
when none is typed in. Read before the typing ends and while the model's board
still holds the card.
-}
lostThread : Bool -> Model -> Maybe LostThread
lostThread sent model =
    case model.typing |> Maybe.andThen (\id -> List.head (List.filter (\c -> c.id == id) (cardsOf model.board))) of
        Just card ->
            Just { card = card.id, question = card.question, typed = typedIn model card.id, sent = sent, escapable = False }

        Nothing ->
            model.lost


cardsOf : Board -> List Card
cardsOf board =
    List.concatMap .cards board.sessions


{-| The lanes the page draws, in the layout's order: each project with what
stands at its sessions' places.
-}
shownLanes : Model -> List ( String, List ( String, Entry ) )
shownLanes model =
    let
        removals : List Sync.Removal
        removals =
            stackRemovals model

        entry : String -> ( String, List ( String, List String ) ) -> Maybe ( String, Entry )
        entry project (( id, _ ) as stack) =
            case List.filter (\r -> r.session == id) removals of
                removal :: _ ->
                    if removal.project == project then
                        Just ( id, Gone removal )

                    else
                        Nothing

                [] ->
                    shownStack model project stack
                        |> Maybe.map (\( s, shown ) -> ( id, Stacked s shown ))
    in
    model.layout
        |> List.map (\( project, lane ) -> ( project, List.filterMap (entry project) lane ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| The projects with a stack the page draws: each with its sessions and their
source groups, a group led by its first card.
-}
shownProjects : Model -> List ( String, List ( Session, List ( Card, List Card ) ) )
shownProjects model =
    let
        stacked : ( String, Entry ) -> Maybe ( Session, List ( Card, List Card ) )
        stacked ( _, entry ) =
            case entry of
                Stacked s shown ->
                    Just ( s, shown )

                Gone _ ->
                    Nothing
    in
    shownLanes model
        |> List.map (\( project, entries ) -> ( project, List.filterMap stacked entries ))
        |> List.filter (not << List.isEmpty << Tuple.second)


{-| A stack with the cards the page draws; Nothing when the board no longer holds
its session.
-}
shownStack : Model -> String -> ( String, List ( String, List String ) ) -> Maybe ( Session, List ( Card, List Card ) )
shownStack model project ( id, groups ) =
    model.board.sessions
        |> List.filter (\s -> s.session == id && s.project == project)
        |> List.head
        |> Maybe.map (\s -> ( s, List.filterMap (shownGroup s) groups ))


shownGroup : Session -> ( String, List String ) -> Maybe ( Card, List Card )
shownGroup session ( _, ids ) =
    case
        ids
            |> List.filterMap (\id -> List.head (List.filter (\c -> c.id == id) session.cards))
    of
        first :: rest ->
            Just ( first, first :: rest )

        [] ->
            Nothing


{-| Each source the page draws, with its project, in page order.
-}
shownSources : Model -> List ( String, String )
shownSources model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (\( session, groups ) -> List.map (\( first, _ ) -> ( first.source, session.project )) groups)


{-| The cards the page draws, in page order.
-}
shownCardsInOrder : Model -> List Card
shownCardsInOrder model =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.concatMap (Tuple.second >> List.concatMap Tuple.second)


{-| The key of the source group that the card leads.
-}
groupKeyOf : Model -> Card -> String
groupKeyOf model first =
    Maybe.withDefault first.id (Dict.get first.id model.groupKeys)


{-| Each slot under its key, with what is drawn for its name inside its own
slots; Nothing for an empty slot.
-}
inSlots : List Slots.Slot -> List ( String, List Slots.Slot -> a ) -> List ( String, Maybe a )
inSlots slots drawn =
    let
        drawnAt : { key : String, name : String, live : Bool, inside : List Slots.Slot } -> Maybe a
        drawnAt slot =
            if slot.live then
                drawn
                    |> List.filter (\( name, _ ) -> name == slot.name)
                    |> List.head
                    |> Maybe.map (\( _, draw ) -> draw slot.inside)

            else
                Nothing
    in
    List.map (\(Slots.Slot slot) -> ( slot.key, drawnAt slot )) slots


orEmptyNodes : List ( String, Maybe (Html Msg) ) -> List ( String, Html Msg )
orEmptyNodes =
    List.map (Tuple.mapSecond (Maybe.withDefault (text "")))


viewProject : Model -> ( String, List ( String, Entry ) ) -> List Slots.Slot -> Html Msg
viewProject model ( project, entries ) slots =
    Piece.board
        { project = fromHome model.board.home project
        , stacks = orEmptyNodes (inSlots slots (List.map (Tuple.mapSecond (viewEntry model)) entries))
        }


viewEntry : Model -> Entry -> List Slots.Slot -> Html Msg
viewEntry model entry slots =
    case entry of
        Stacked session sources ->
            viewSession model session sources slots

        Gone removal ->
            Piece.removedLine { name = removal.name, unsent = removal.unsent, refused = removal.refused }


{-| The path with the home folder it is under written as ~. A home folder of ""
or "/" leaves every path whole.
-}
fromHome : String -> String -> String
fromHome home path =
    let
        folder : String
        folder =
            if String.endsWith "/" home then
                String.dropRight 1 home

            else
                home
    in
    if folder == "" then
        path

    else if path == folder then
        "~"

    else if String.startsWith (folder ++ "/") path then
        "~" ++ String.dropLeft (String.length folder) path

    else
        path


{-| What a session's Work line shows of closing its tab: the button, gone
once a close is asked, the mark of one not yet taken and why one was refused.
-}
closeOf : Model -> Session -> { onClose : Maybe Msg, unsent : Bool, refused : Maybe String }
closeOf model session =
    { onClose =
        if session.closable && not (Sync.closeAsked session.session model.sync) then
            Just (ClosePressed session.session)

        else
            Nothing
    , unsent = Sync.closeUnsent session.session model.sync
    , refused = Sync.closeRefusal session.session model.sync
    }


viewSession : Model -> Session -> List ( Card, List Card ) -> List Slots.Slot -> Html Msg
viewSession model session sources slots =
    let
        shown : List Card
        shown =
            List.concatMap Tuple.second sources

        positions : Dict String Int
        positions =
            shown
                |> List.indexedMap (\index c -> ( c.id, index + 1 ))
                |> Dict.fromList

        viewGroup : ( Card, List Card ) -> List Slots.Slot -> Piece.Source Msg
        viewGroup ( first, members ) cardSlots =
            let
                above : Repeats.Above
                above =
                    Repeats.above { project = session.project, prefixes = model.board.prefixes }
                        first.source
                        (Maybe.withDefault "" (Dict.get first.source model.beadTitles))
                        first.briefingDoc
            in
            { name = first.source
            , title = Dict.get first.source model.beadTitles
            , briefing = first.briefingDoc
            , open = Set.member ( session.session, first.source ) model.openBriefings
            , cards = orEmptyNodes (inSlots cardSlots (List.map (\c -> ( c.id, \_ -> viewCard model session above (Maybe.withDefault 0 (Dict.get c.id positions)) c )) members))
            }
    in
    (session.firstPrompt
        |> Maybe.map
            (\prompt ->
                Piece.startedStack
                    { text = prompt
                    , open = Set.member ( session.session, "first-prompt" ) model.openMessages
                    , onToggle = LastMessageToggled session.session "first-prompt"
                    }
                    session.scheduledFor
                    session.landing
                    session.landNote
            )
        |> Maybe.withDefault Piece.removableStack
    )
        (namingOf model { session = session.session, project = "" } (calledNow model session))
        (markOf model session)
        (removeOf model session)
        { session = session.session
        , activity =
            if List.any (\c -> model.typing == Just c.id) shown then
                Piece.ActiveTyping

            else if List.any (\c -> model.focused == Just c.id) shown then
                Piece.Active

            else if model.focused == Nothing && List.any (\c -> startHere model == Just c.id) shown then
                Piece.StartingHere

            else
                Piece.Inactive
        , sources = inSlots slots (List.map (\(( first, _ ) as group) -> ( groupKeyOf model first, viewGroup group )) sources)
        , answered = List.length (List.filter (\c -> (drawnCard model c).status == Answered) session.cards)
        , total = List.length shown
        , sending = Maybe.map List.length (Sync.sending session.session model.sync)
        , refused = Sync.sendRefusal session.session model.sync
        , onSend = SendPressed session.session
        , prefixes = model.board.prefixes
        , onBead = \id -> BeadOpened id session.project
        , onBeadHover = \id anchor -> BeadHovered id session.project anchor
        , onBeadLeave = BeadHoverEnded
        , onToggleBriefing = BriefingToggled session.session
        , project = session.project
        , onFile = FileOpened session.session
        , waiting = session.waiting
        , waitingOpen = Set.member session.session model.openWaiting
        , onToggleWaiting = WaitingToggled session.session
        }


{-| What the session's stack calls it: its name, else its id.
-}
headingOf : Session -> String
headingOf session =
    Maybe.withDefault session.session session.name


{-| The heading of the session with that id; the id itself when the board does
not hold it or the page shows it removed.
-}
calledBy : Model -> String -> String
calledBy model id =
    if removalOf model id /= Nothing then
        id

    else
        model.board.sessions
            |> List.filter (\s -> s.session == id)
            |> List.head
            |> Maybe.map (calledNow model)
            |> Maybe.withDefault id


{-| An idle session's last messages, with whether each is open.
-}
lastMessagesOf : Model -> Session -> Piece.LastMessages Msg
lastMessagesOf model session =
    let
        isOpen : String -> Bool
        isOpen part =
            Set.member ( session.session, part ) model.openMessages
    in
    { lastPrompt = session.lastPrompt
    , promptOpen = isOpen "last-prompt"
    , onTogglePrompt = LastMessageToggled session.session "last-prompt"
    , response = session.lastMessageDoc
    , responseOpen = isOpen "last-response"
    , onToggleResponse = LastMessageToggled session.session "last-response"
    }


{-| The mark of a session that was replaced or, failing that, ended. Its
successor can be followed to when the page draws a stack for it.
-}
markOf : Model -> Session -> Maybe (Piece.Mark Msg)
markOf model session =
    case session.replacedBy of
        Just successor ->
            Just
                (Piece.ReplacedBy
                    { successor = calledBy model successor
                    , follow =
                        if hasStack model successor then
                            Just (SuccessorPressed successor)

                        else
                            Nothing
                    }
                )

        Nothing ->
            if session.ended then
                Just Piece.Ended

            else
                Nothing


hasStack : Model -> String -> Bool
hasStack model id =
    shownProjects model
        |> List.concatMap Tuple.second
        |> List.any (\( session, _ ) -> session.session == id)


removeOf : Model -> Session -> Piece.Remove Msg
removeOf model session =
    { asking = Maybe.map .session model.removing == Just session.session
    , onRemove = RemovePressed session.session
    , onYes = RemoveConfirmed session.session
    , onNo = RemoveDeclined
    }


viewCard : Model -> Session -> Repeats.Above -> Int -> Card -> Html Msg
viewCard model session above position card =
    -- Lazy, with arguments that stay the same values across keystrokes in
    -- another card, so typing redraws only the card typed in.
    let
        place : Piece.Place
        place =
            placeOf model card

        inputs : String
        inputs =
            inputsOf above (Dict.get card.id model.optionDetails) (Maybe.withDefault "" (Dict.get card.id model.typed))

        -- The value the model holds, not a new one, so that lazy sees it as is.
        earlier : Piece.Earlier
        earlier =
            Maybe.withDefault Piece.EarlierShort (Dict.get card.id model.earlier)

        seat : Int
        seat =
            seatOf position (shiftKey model card.id)
    in
    case ( Maybe.andThen (Dict.get card.id) model.pressed, Dict.get card.id model.marks ) of
        ( Nothing, Just mark ) ->
            lazyMarkedCardView session seat mark place inputs model.open earlier model.board.prefixes

        ( Nothing, Nothing ) ->
            lazyCardView session seat card place inputs model.open earlier model.board.prefixes

        -- Lazy as well, as a node of another kind would replace the pressed one.
        ( Just held, _ ) ->
            let
                mark : Sync.Mark
                mark =
                    { card = drawnCard model card
                    , unsent = held.note.unsent
                    , sending = held.note.sending
                    , locked = isLocked model card.id
                    , refused = held.note.refused
                    }
            in
            lazyMarkedCardView session seat mark place inputs model.open earlier model.board.prefixes


{-| A card's position and what its box is told of Shift, as one Int: lazy takes
no more than eight arguments, and compares an Int by its value. fromSeat reads
it back.
-}
seatOf : Int -> Maybe (Piece.ShiftKey Msg) -> Int
seatOf position shift =
    position * 8 + (shift |> Maybe.map shiftCode |> Maybe.withDefault 0)


shiftCode : Piece.ShiftKey Msg -> Int
shiftCode key =
    4
        + (if key.pressed then
            1

           else
            0
          )
        + (if key.held then
            2

           else
            0
          )


{-| The position seatOf was given, and what its Shift key said; nothing on a
computer.
-}
fromSeat : Int -> ( Int, Maybe { pressed : Bool, held : Bool } )
fromSeat seat =
    let
        code : Int
        code =
            modBy 8 seat
    in
    ( seat // 8
    , if code < 4 then
        Nothing

      else
        Just { pressed = modBy 2 code == 1, held = code >= 6 }
    )


{-| What stands above a card, the option whose details it shows and what is
typed on it, as one String: lazy takes no more than eight arguments, and
compares a String by its value. fromInputs reads it back.
-}
inputsOf : Repeats.Above -> Maybe String -> String -> String
inputsOf above shownOption typed =
    String.fromInt (String.length above)
        ++ ":"
        ++ above
        ++ (case shownOption of
                Just option ->
                    String.fromInt (String.length option) ++ ":" ++ option ++ typed

                Nothing ->
                    ":" ++ typed
           )


fromInputs : String -> { above : Repeats.Above, shownOption : Maybe String, typed : String }
fromInputs inputs =
    let
        ( above, afterAbove ) =
            takeSized inputs

        ( shownOption, typed ) =
            takeSized afterAbove
    in
    { above = Maybe.withDefault Repeats.none above, shownOption = shownOption, typed = typed }


{-| Takes a part written as its length, ":" and the part off the front; Nothing
for one written with no length.
-}
takeSized : String -> ( Maybe String, String )
takeSized inputs =
    let
        size : String
        size =
            String.indexes ":" inputs
                |> List.head
                |> Maybe.map (\colon -> String.left colon inputs)
                |> Maybe.withDefault ""

        rest : String
        rest =
            String.dropLeft (String.length size + 1) inputs
    in
    case String.toInt size of
        Just length ->
            ( Just (String.left length rest), String.dropLeft length rest )

        Nothing ->
            ( Nothing, rest )


lazyCardView : Session -> Int -> Card -> Piece.Place -> String -> Set ( String, String ) -> Piece.Earlier -> List String -> Html Msg
lazyCardView =
    Html.Lazy.lazy8 (\session seat card place inputs open earlier prefixes -> cardView session seat card place inputs open earlier prefixes)


cardView : Session -> Int -> Card -> Piece.Place -> String -> Set ( String, String ) -> Piece.Earlier -> List String -> Html Msg
cardView session seat card place inputs open earlier prefixes =
    Piece.card (cardConfig session seat card place inputs open earlier prefixes)


lazyMarkedCardView : Session -> Int -> Sync.Mark -> Piece.Place -> String -> Set ( String, String ) -> Piece.Earlier -> List String -> Html Msg
lazyMarkedCardView =
    Html.Lazy.lazy8 (\session seat mark place inputs open earlier prefixes -> markedCardView session seat mark place inputs open earlier prefixes)


markedCardView : Session -> Int -> Sync.Mark -> Piece.Place -> String -> Set ( String, String ) -> Piece.Earlier -> List String -> Html Msg
markedCardView session seat mark place inputs open earlier prefixes =
    Piece.notedCard mark (cardConfig session seat mark.card place inputs open earlier prefixes)


cardConfig :
    Session
    -> Int
    -> Card
    -> Piece.Place
    -> String
    -> Set ( String, String )
    -> Piece.Earlier
    -> List String
    -> Piece.CardConfig Msg
cardConfig session seat card place inputs open earlier prefixes =
    let
        ( position, shift ) =
            fromSeat seat

        { above, shownOption, typed } =
            fromInputs inputs
    in
    { position = position
    , shift = Maybe.map (shiftKeyFor card.id) shift
    , card = card
    , answer = answerOf card
    , place = place
    , details = \title -> Set.member ( card.id, title ) open
    , optionDetails = shownOption
    , onPick = AnswerPressed card.id
    , onPark = LaterPressed card.id
    , onType = TypedChanged card.id
    , onUse = TypedUsed card.id
    , onEnter = TypedKeyed card.id
    , onToggle = DetailToggled card.id
    , onFocus = CardFocused card.id
    , onChip = ChipPressed card.id
    , onFieldFocus = FieldFocused card.id
    , onFieldBlur = FieldBlurred card.id
    , optionKeys = Keys.optionKeys
    , typed = typed
    , prefixes = prefixes
    , onBead = \id -> BeadOpened id session.project
    , onBeadHover = \id anchor -> BeadHovered id session.project anchor
    , onBeadLeave = BeadHoverEnded
    , project = session.project
    , onFile = FileOpened session.session
    , onPress = pressDecoder
    , above = above
    , earlier =
        { content = earlier
        , onPress = EarlierPressed card.id (card.follows |> Maybe.map .card |> Maybe.withDefault "")
        }
    }


{-| The open quotes with the reply put in the one that waits for it; a quote
folded since it asked stays folded. A good reply also replaces a refusal, as
the failure may be of an earlier press's request.
-}
withEarlierResult : String -> Result String Card -> Dict String Piece.Earlier -> Dict String Piece.Earlier
withEarlierResult card result quotes =
    case ( Dict.get card quotes, result ) of
        ( Just Piece.EarlierLoading, Ok shown ) ->
            Dict.insert card (Piece.EarlierShown shown) quotes

        ( Just (Piece.EarlierRefused _), Ok shown ) ->
            Dict.insert card (Piece.EarlierShown shown) quotes

        ( Just Piece.EarlierLoading, Err why ) ->
            Dict.insert card (Piece.EarlierRefused why) quotes

        _ ->
            quotes


{-| What this box is told of Shift; nothing on a computer.
-}
shiftKey : Model -> String -> Maybe (Piece.ShiftKey Msg)
shiftKey model box =
    if model.touch then
        Just (shiftKeyFor box { pressed = Set.member box model.shiftPressed, held = Set.member box model.shiftHeld })

    else
        Nothing


shiftKeyFor : String -> { pressed : Bool, held : Bool } -> Piece.ShiftKey Msg
shiftKeyFor box state =
    { pressed = state.pressed, held = state.held, onPress = ShiftPressed box, onRelease = ShiftReleased box }


{-| Where the owner's attention is on a card, held to the shape the card had when
a press not yet released began, where that differs.
-}
placeOf : Model -> Card -> Piece.Place
placeOf model card =
    let
        live : Piece.Place
        live =
            livePlaceOf model card
    in
    case Maybe.map .drawn (Maybe.andThen (Dict.get card.id) model.pressed) of
        Just drawn ->
            if drawn == Piece.drawnAs (answerOf (drawnCard model card)) live then
                live

            else
                Piece.Held drawn live

        Nothing ->
            live


{-| Where the owner's attention is on a card: typing in it, on it, the card to
start with, or elsewhere.
-}
livePlaceOf : Model -> Card -> Piece.Place
livePlaceOf model card =
    if model.typing == Just card.id then
        Piece.Typing (Maybe.withDefault "" (Dict.get card.id model.typed))

    else if model.focused == Just card.id then
        Piece.Focused

    else if model.focused == Nothing && startHere model == Just card.id then
        Piece.StartHere

    else
        Piece.NoPlace


{-| The card to start with: the first open card in the order the page draws them.
-}
startHere : Model -> Maybe String
startHere model =
    shownCardsInOrder model
        |> List.filter (\c -> (drawnCard model c).status == Open)
        |> List.head
        |> Maybe.map .id


{-| How a card is answered: an answer equal to one of its options is picked,
any other answer is typed.
-}
answerOf : Card -> Piece.Answer
answerOf card =
    case card.status of
        Later ->
            Piece.Parked

        Answered ->
            if List.member card.answer card.options then
                Piece.Picked card.answer

            else
                Piece.Typed card.answer

        _ ->
            Piece.Open

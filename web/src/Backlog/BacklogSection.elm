module Backlog.BacklogSection exposing
    ( BeadMarks
    , BeadTick
    , Context
    , Msg(..)
    , State
    , backlogProject
    , beadKeyDecoder
    , choiceKeyDecoder
    , closeChoices
    , decoder
    , drawnProjects
    , encode
    , findField
    , holdBackRefusal
    , initial
    , nothingFound
    , priorityOf
    , read
    , readyCount
    , reportStep
    , schedulerSwitch
    , selectionButton
    , selectionOf
    , slotsField
    , stillListed
    , untickStarted
    , update
    , viewBacklog
    , viewSlots
    )

{-| The Backlog section: what it holds, what its messages do to that, the keys
it takes, how it is saved and how it is drawn. It sends nothing itself: its
reads and what else a message needs from outside the section are returned as
effects.
-}

import Backlog.HoldingList as HoldingList
import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Html exposing (Attribute, Html, button, div, h2, h3, input, label, li, p, section, span, text, ul)
import Html.Attributes exposing (attribute, checked, class, disabled, id, placeholder, title, type_, value)
import Html.Events exposing (on, onClick, onInput, stopPropagationOn, targetValue)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls as Controls
import Kit.Keys as Keys
import Kit.ReportStep as ReportStep
import Kit.RichView as RichView
import Kit.SavedFields as SavedFields
import Kit.Scroll as Scroll
import Set exposing (Set)
import State.Changes.Change as Change
import State.Changes.Start as Start
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog exposing (Backlog)


type alias State =
    { backlog : Maybe Backlog
    , focusedBead : Maybe Backlog.Ref -- the backlog's focus, apart from the threads'
    , choosing : Maybe Backlog.Ref -- the bead whose priority choices are open
    , ticked : List Backlog.Ref -- the backlog's selection, in the order it shows them
    , unfolded : List Backlog.Ref -- the entries of the holding list that show what waits behind them
    , foldedBacklogProjects : Set String -- project folders, as two projects can have one name
    , backlogLabels : String -- the text of the field "Find by label"
    , slotsTyped : Maybe String -- the text of the field "Slots" that is not set
    , slotsInvalid : Bool -- the last change event of that field named no number of slots
    , slotsHeldBack : Bool -- docket's refusal came over typed text, and is hidden until a change event ends it
    }


initial : State
initial =
    { backlog = Nothing
    , focusedBead = Nothing
    , choosing = Nothing
    , ticked = []
    , unfolded = []
    , foldedBacklogProjects = Set.empty
    , backlogLabels = ""
    , slotsTyped = Nothing
    , slotsInvalid = False
    , slotsHeldBack = False
    }


type Msg
    = BacklogTick
    | BacklogLoaded (Result String Backlog)
    | BeadFocused Backlog.Ref
    | BeadMoved Backlog.Ref
    | ChoicesOpened Backlog.Ref
    | ChoicesClosed
    | PriorityChosen Backlog.Ref Int
    | BacklogProjectToggled String
    | BacklogLabelsTyped String
    | BeadTicked Backlog.Ref
    | HoldingToggled Backlog.Ref
    | SelectionStartPressed
    | SlotsTyped String
    | SlotsSet Int String -- the cores and the text of the field


{-| What the section reads and does not own. The priorities are the queue's,
which the section draws over the backlog.
-}
type alias Context =
    { page : String
    , restoring : Bool -- a page restoring a report reads nothing
    , priorities : UnsentPriorities.Queue
    }


{-| The read of the backlog that the page asks for.
-}
read : String -> Effect Msg
read page =
    Ask (Requests.backlogRequest page) (Requests.backlogResult >> BacklogLoaded)


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        BacklogTick ->
            ( state
            , if context.restoring then
                []

              else
                [ read context.page ]
            )

        BacklogLoaded (Ok backlog) ->
            ( takeBacklog context.priorities backlog state, [ BacklogTaken backlog.seq ] )

        BacklogLoaded (Err _) ->
            -- The backlog last shown stays, and the next tick reads again.
            ( state, [] )

        BeadFocused bead ->
            ( { state | focusedBead = Just bead }, [] )

        BeadMoved bead ->
            ( { state | focusedBead = Just bead }, [ Do (Scroll.jumpTo (beadRowId bead)) ] )

        ChoicesOpened bead ->
            ( { state | choosing = Just bead }, [] )

        ChoicesClosed ->
            ( closeChoices state, [] )

        PriorityChosen bead priority ->
            ( closeChoices state, [ SetPriority bead priority ] )

        BacklogProjectToggled folder ->
            ( toggleBacklogFold folder state, [] )

        BacklogLabelsTyped words ->
            ( dropUnlisted context.priorities { state | backlogLabels = words }, [] )

        BeadTicked bead ->
            ( { state | ticked = toggled bead state.ticked }, [] )

        HoldingToggled bead ->
            ( { state | unfolded = toggled bead state.unfolded }, [] )

        SelectionStartPressed ->
            ( state, Maybe.withDefault [] (Maybe.map (StartOn >> List.singleton) (selectionOf state)) )

        SlotsTyped typed ->
            ( { state | slotsTyped = Just typed }, [] )

        SlotsSet cores typed ->
            setSlots cores typed state


{-| Takes the change event of the field "Slots", which ends a refusal: a number
of slots is set, and any other text stays in the field, with why.
-}
setSlots : Int -> String -> State -> ( State, List (Effect Msg) )
setSlots cores typed state =
    case slotsIn cores typed of
        Just slots ->
            ( { state | slotsTyped = Nothing, slotsInvalid = False, slotsHeldBack = False }
            , [ Made (Change.draft (Change.SetSlots { slots = slots, followed = False })) ]
            )

        Nothing ->
            ( { state | slotsTyped = Just typed, slotsInvalid = True, slotsHeldBack = False }, [ FollowSlots ] )


{-| The number of slots the text names: a whole number from 0 to the cores.
-}
slotsIn : Int -> String -> Maybe Int
slotsIn cores typed =
    String.toInt typed
        |> Maybe.andThen
            (\slots ->
                if slots >= 0 && slots <= cores then
                    Just slots

                else
                    Nothing
            )


closeChoices : State -> State
closeChoices state =
    { state | choosing = Nothing }


{-| How a report lists the message, given what the section held before it. A
tick is left out, and so are a failed read of the backlog and one that leaves
the backlog held as it is. The first answer is listed even when it lists no
project.
-}
reportStep : Context -> Msg -> State -> ReportStep.Step
reportStep context msg state =
    case msg of
        BacklogTick ->
            ReportStep.Unlisted "BacklogTick"

        BacklogLoaded (Ok backlog) ->
            -- A read whose seq alone moved is kept only when it settles a change.
            if
                Just ( backlog.projects, backlog.reportBeads, backlog.holding )
                    /= Maybe.map (\held -> ( held.projects, held.reportBeads, held.holding )) state.backlog
                    || UnsentPriorities.settles backlog.seq context.priorities
            then
                ReportStep.Listed "BacklogLoaded"

            else
                ReportStep.Unlisted "BacklogLoaded"

        BacklogLoaded (Err _) ->
            ReportStep.Unlisted "BacklogLoaded"

        BeadFocused _ ->
            ReportStep.Listed "BeadFocused"

        BeadMoved _ ->
            ReportStep.Listed "BeadMoved"

        ChoicesOpened _ ->
            ReportStep.Listed "ChoicesOpened"

        ChoicesClosed ->
            ReportStep.Listed "ChoicesClosed"

        PriorityChosen _ _ ->
            ReportStep.Listed "PriorityChosen"

        BacklogProjectToggled _ ->
            ReportStep.Listed "BacklogProjectToggled"

        BacklogLabelsTyped _ ->
            ReportStep.Typing "BacklogLabelsTyped"

        BeadTicked _ ->
            ReportStep.Listed "BeadTicked"

        HoldingToggled _ ->
            ReportStep.Listed "HoldingToggled"

        SelectionStartPressed ->
            ReportStep.Listed "SelectionStartPressed"

        SlotsTyped _ ->
            ReportStep.Typing "SlotsTyped"

        SlotsSet _ _ ->
            ReportStep.Listed "SlotsSet"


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
            (\named -> Keys.keyedOnce |> Decode.map (\() -> choiceKeyed bead named))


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


beadKeyDecoder : UnsentPriorities.Queue -> State -> Decoder Msg
beadKeyDecoder priorities state =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (Keys.lookup Keys.Bead) of
                    Just Keys.NextBead ->
                        beadMove priorities state 1

                    Just Keys.PreviousBead ->
                        beadMove priorities state -1

                    Just Keys.Priority ->
                        case focusedListedBead priorities state of
                            Just bead ->
                                Keys.keyedOnce |> Decode.map (\() -> ChoicesOpened bead)

                            Nothing ->
                                Decode.fail "no bead is focused"

                    _ ->
                        Decode.fail "not a bead key"
            )


beadMove : UnsentPriorities.Queue -> State -> Int -> Decoder Msg
beadMove priorities state offset =
    Keys.keyedOutsideFields
        |> Decode.andThen
            (\() ->
                case beadAfter priorities state offset of
                    Just bead ->
                        Decode.succeed (BeadMoved bead)

                    Nothing ->
                        Decode.fail "no bead to move to"
            )


{-| The bead `offset` places from the focused one, clamped to the list's ends;
the first bead when nothing listed is focused.
-}
beadAfter : UnsentPriorities.Queue -> State -> Int -> Maybe Backlog.Ref
beadAfter priorities state offset =
    let
        beads : List Backlog.Ref
        beads =
            List.map Tuple.first (listedBeads priorities state)
    in
    case focusedListedBead priorities state of
        Just focused ->
            Keys.neighbour focused offset beads

        Nothing ->
            List.head beads


focusedListedBead : UnsentPriorities.Queue -> State -> Maybe Backlog.Ref
focusedListedBead priorities state =
    state.focusedBead
        |> Maybe.andThen
            (\focused ->
                if isListed priorities state focused then
                    Just focused

                else
                    Nothing
            )


isListed : UnsentPriorities.Queue -> State -> Backlog.Ref -> Bool
isListed priorities state bead =
    priorityOf priorities state bead /= Nothing


{-| The priority the bead shows; Nothing when the backlog does not list it.
-}
priorityOf : UnsentPriorities.Queue -> State -> Backlog.Ref -> Maybe Int
priorityOf priorities state bead =
    listedBeads priorities state
        |> List.filter (Tuple.first >> (==) bead)
        |> List.head
        |> Maybe.map (Tuple.second >> .priority)


{-| The backlog's beads and epics as drawn, top to bottom: none of a folded
project.
-}
listedBeads : UnsentPriorities.Queue -> State -> List ( Backlog.Ref, Backlog.Item )
listedBeads priorities state =
    searchedProjects priorities state
        |> List.filter (\( project, _ ) -> not (Set.member project.project state.foldedBacklogProjects))
        |> List.concatMap
            (\( project, found ) ->
                List.map (\item -> ( { project = project.project, id = item.id }, item )) (Backlog.inOrder found)
            )


{-| The projects the backlog draws, each with what the search leaves of its
beads. While searching, one with no match is left out, unless it could not be
read.
-}
searchedProjects : UnsentPriorities.Queue -> State -> List ( Backlog.Project, Backlog.Found )
searchedProjects priorities state =
    drawnProjects priorities state
        |> List.map (\project -> ( project, Backlog.find state.backlogLabels project.beads ))
        |> List.filter (\( project, found ) -> not (searching state) || project.error /= Nothing || found.matches > 0)


searching : State -> Bool
searching state =
    String.trim state.backlogLabels /= ""


drawnProjects : UnsentPriorities.Queue -> State -> List Backlog.Project
drawnProjects priorities state =
    List.map (UnsentPriorities.laidOver priorities) (projectsOf state.backlog)


{-| Folds or unfolds the backlog's project in the folder. Folding it takes the
focus and the open choices from its beads; its ticks stay.
-}
toggleBacklogFold : String -> State -> State
toggleBacklogFold folder state =
    if Set.member folder state.foldedBacklogProjects then
        { state | foldedBacklogProjects = Set.remove folder state.foldedBacklogProjects }

    else
        { state
            | foldedBacklogProjects = Set.insert folder state.foldedBacklogProjects
            , focusedBead = beadOutside folder state.focusedBead
            , choosing = beadOutside folder state.choosing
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
                Backlog.inOrder { beads = project.beads, above = Set.empty }
                    |> List.map (\item -> { project = project.project, id = item.id })
                    |> List.filter (\bead -> List.member bead ticked)
        )
        projects
        |> List.filter (.id >> Start.canSend)


{-| What a start on the ticked beads is on; Nothing with none ticked or when
their project takes no start. The ticks are of one project.
-}
selectionOf : State -> Maybe Start.Selection
selectionOf state =
    projectsOf state.backlog
        |> List.filter (\project -> List.any (.project >> (==) project.project) state.ticked)
        |> List.filterMap .startAs
        |> List.head
        |> Maybe.map (\name -> { project = name, beads = List.map .id state.ticked })


{-| Once docket confirmed this start, leaves the ticks it did not send.
-}
untickStarted : Maybe Start.Pending -> State -> State
untickStarted confirmed state =
    case confirmed of
        Just start ->
            let
                paths : List String
                paths =
                    projectsOf state.backlog
                        |> List.filter (.startAs >> (==) (Just start.project))
                        |> List.map .project

                sent : Backlog.Ref -> Bool
                sent bead =
                    List.member bead.project paths && List.member bead.id (Maybe.withDefault [] start.beads)
            in
            { state | ticked = List.filter (not << sent) state.ticked }

        Nothing ->
            state


{-| Puts a read of the backlog on the page.
-}
takeBacklog : UnsentPriorities.Queue -> Backlog -> State -> State
takeBacklog priorities backlog state =
    dropUnlisted priorities { state | backlog = Just backlog, unfolded = stillHolding backlog state.unfolded }


{-| The unfolded entries that are still on the holding list; one that left it is
forgotten.
-}
stillHolding : Backlog -> List Backlog.Ref -> List Backlog.Ref
stillHolding backlog unfolded =
    let
        entries : List Backlog.Ref
        entries =
            Maybe.withDefault [] backlog.holding
                |> List.map (\entry -> { project = entry.project, id = entry.id })
    in
    List.filter (\bead -> List.member bead entries) unfolded


{-| Takes the focus and the open choices from a bead the backlog no longer lists.
-}
dropUnlisted : UnsentPriorities.Queue -> State -> State
dropUnlisted priorities state =
    let
        keptIfListed : Maybe Backlog.Ref -> Maybe Backlog.Ref
        keptIfListed bead =
            if Maybe.map (isListed priorities state) bead == Just True then
                bead

            else
                Nothing
    in
    { state | focusedBead = keptIfListed state.focusedBead, choosing = keptIfListed state.choosing }


beadRowId : Backlog.Ref -> String
beadRowId bead =
    "bead-" ++ bead.project ++ "-" ++ bead.id


{-| The section's fields of the page's saved state, each left out when empty.
-}
encode : State -> List ( String, Encode.Value )
encode state =
    SavedFields.encodeFoldedProjects "foldedBacklogProjects" state.foldedBacklogProjects
        ++ encodeBacklogLabels state.backlogLabels
        ++ encodeBeadRef "focusedBead" state.focusedBead
        ++ encodeBeadRef "choosing" state.choosing
        ++ encodeBacklog state.backlog
        ++ encodeTicked state.ticked
        ++ encodeUnfolded state.unfolded


{-| Reads what encode wrote from the page's saved state; a field left out, as in
a page saved before it, is empty.
-}
decoder : Decoder State
decoder =
    Decode.map7 State
        (Decode.oneOf [ Decode.field "backlog" (Decode.map Just Backlog.decoder), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "focusedBead" (Decode.map Just beadRefDecoder), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "choosing" (Decode.map Just beadRefDecoder), Decode.succeed Nothing ])
        (Decode.oneOf [ Decode.field "ticked" (Decode.list beadRefDecoder), Decode.succeed [] ])
        (Decode.oneOf [ Decode.field "unfoldedHolding" (Decode.list beadRefDecoder), Decode.succeed [] ])
        (SavedFields.foldedProjectsDecoder "foldedBacklogProjects")
        (Decode.oneOf [ Decode.field "backlogLabels" Decode.string, Decode.succeed "" ])
        -- neither typed text nor what the page says of it is kept over a reload
        |> Decode.map2 (|>) (Decode.succeed Nothing)
        |> Decode.map2 (|>) (Decode.succeed False)
        |> Decode.map2 (|>) (Decode.succeed False)


{-| The text of the backlog's field; nothing when empty, as a page saved before
it.
-}
encodeBacklogLabels : String -> List ( String, Encode.Value )
encodeBacklogLabels words =
    if words == "" then
        []

    else
        [ ( "backlogLabels", Encode.string words ) ]


encodeBacklog : Maybe Backlog -> List ( String, Encode.Value )
encodeBacklog answered =
    case answered of
        Just backlog ->
            [ ( "backlog", Backlog.encode backlog ) ]

        Nothing ->
            []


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


{-| The section after docket's answer to a change: its refusal of a number of
slots that comes over typed text is held back from view.
-}
holdBackRefusal : Change.Reply -> Change.Action -> State -> State
holdBackRefusal reply action state =
    case ( reply, action ) of
        ( Change.Refused _, Change.SetSlots _ ) ->
            { state | slotsHeldBack = state.slotsTyped /= Nothing }

        _ ->
            state


{-| The section's page. It takes what wraps the section's messages, the priority
queue, the drawn scheduler switch, the sessions on beads and the messages of
what the rest of the page handles.
-}
viewBacklog :
    { toMsg : Msg -> msg
    , priorities : UnsentPriorities.Queue
    , scheduler : Html msg
    , onBead : String -> String -> msg
    , onBeadHover : String -> String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , sessionOf : String -> String -> Maybe { label : String, onPress : msg }
    }
    -> State
    -> List (Html msg)
viewBacklog config state =
    if List.isEmpty (projectsOf state.backlog) then
        [ config.scheduler ]

    else
        let
            searched : List ( Backlog.Project, Backlog.Found )
            searched =
                searchedProjects config.priorities state

            nothing : List (Html msg)
            nothing =
                if searching state && List.all (\( _, found ) -> found.matches == 0) searched then
                    [ nothingFound (String.trim state.backlogLabels) ]

                else
                    []
        in
        findField { words = state.backlogLabels, onType = BacklogLabelsTyped >> config.toMsg }
            :: selectionButton { count = List.length state.ticked, onStart = config.toMsg SelectionStartPressed }
            :: config.scheduler
            :: holdingList config state
            ++ List.map (viewBacklogProject config state) searched
            ++ nothing


{-| The list of what holds the backlog back, of every project whatever is
searched for or folded.
-}
holdingList :
    { a
        | toMsg : Msg -> msg
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
    }
    -> State
    -> List (Html msg)
holdingList config state =
    HoldingList.view
        { projects = projectsOf state.backlog
        , holding = Maybe.andThen .holding state.backlog
        , unfolded = state.unfolded
        , onToggle = HoldingToggled >> config.toMsg
        , onBead = config.onBead
        , onBeadHover = config.onBeadHover
        , onBeadLeave = config.onBeadLeave
        }
        |> Maybe.map List.singleton
        |> Maybe.withDefault []


viewBacklogProject :
    { a
        | toMsg : Msg -> msg
        , priorities : UnsentPriorities.Queue
        , onBead : String -> String -> msg
        , onBeadHover : String -> String -> RichView.Anchor -> msg
        , onBeadLeave : msg
        , sessionOf : String -> String -> Maybe { label : String, onPress : msg }
    }
    -> State
    -> ( Backlog.Project, Backlog.Found )
    -> Html msg
viewBacklogProject config state ( project, found ) =
    let
        ref : String -> Backlog.Ref
        ref id =
            { project = project.project, id = id }
    in
    backlogProject
        { name = project.name
        , beads = found.beads
        , above = found.above
        , searching = searching state
        , error = project.error
        , readyError = project.readyError
        , cannotStartOutside = startFolderRefusing state.backlog project
        , count =
            if searching state && project.error == Nothing then
                Backlog.matchText found.matches (List.length project.beads)

            else
                Backlog.countText project
        , folded = Set.member project.project state.foldedBacklogProjects
        , onToggle = config.toMsg (BacklogProjectToggled project.project)
        , rowId = ref >> beadRowId
        , marksOf = ref >> beadMarks config.priorities state
        , tickOf = ref >> beadTick state project
        , onTick = ref >> BeadTicked >> config.toMsg
        , onBead = \id -> config.onBead id project.project
        , onBeadHover = \id anchor -> config.onBeadHover id project.project anchor
        , onBeadLeave = config.onBeadLeave
        , onFocus = ref >> BeadFocused >> config.toMsg
        , onOpenChoices = ref >> ChoicesOpened >> config.toMsg
        , onChoose = \id priority -> config.toMsg (PriorityChosen (ref id) priority)
        , sessionOf = config.sessionOf project.name
        }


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
beadTick : State -> Backlog.Project -> Backlog.Ref -> BeadTick
beadTick state project bead =
    let
        ticked : Bool
        ticked =
            List.member bead state.ticked

        unsendable : Bool
        unsendable =
            not (Start.canSend bead.id)
    in
    { ticked = ticked
    , disabled =
        unsendable
            || (not ticked
                    && (project.startAs == Nothing || List.any (.project >> (/=) bead.project) state.ticked)
               )
    , unsendable = unsendable
    }


beadMarks : UnsentPriorities.Queue -> State -> Backlog.Ref -> BeadMarks
beadMarks priorities state bead =
    { focused = state.focusedBead == Just bead
    , choosing = state.choosing == Just bead
    , unsent = UnsentPriorities.unsent bead priorities
    , refused = UnsentPriorities.refusal bead priorities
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


{-| The button that starts a session on the ticked beads, counting them. While
any is ticked its line stays in view under the bar.
-}
selectionButton : { count : Int, onStart : msg } -> Html msg
selectionButton config =
    let
        ( label, kept ) =
            if config.count == 0 then
                ( "Start work on selected", [] )

            else
                -- Scroll.elm scrolls beads clear of the line by this id.
                ( "Start work on selected (" ++ String.fromInt config.count ++ ")", [ id "selection-bar" ] )
    in
    div (class "selection-bar" :: kept)
        [ button [ id "start-selected", disabled (config.count == 0), onClick config.onStart ] [ text label ] ]


{-| Whether the scheduler is on, over one button for the other state, with the
drawn field of the slots, the bead it starts next, shown only while it is on,
the mark of a press not yet sent, why the last press was not applied and, below
them, the line of the slots taken.
-}
schedulerSwitch : { on : Bool, next : Maybe Snapshot.Next, slots : Maybe (Html msg), line : Maybe String, unsent : Bool, refused : Maybe String, onPress : Bool -> msg } -> Html msg
schedulerSwitch config =
    let
        ( state, press ) =
            if config.on then
                ( "Scheduler on", "Stop the scheduler" )

            else
                ( "Scheduler off", "Start the scheduler" )
    in
    div [ class "scheduler", attribute "data-piece" "scheduler", attribute "data-state" "default" ]
        (List.filterMap identity
            [ Just (button [ onClick (config.onPress (not config.on)) ] [ text press ])
            , Just (span [ attribute "data-part" "state" ] [ text state ])
            , config.slots
            , if config.on then
                Maybe.map (\next -> span [ attribute "data-part" "next" ] [ text ("Next: " ++ next.id ++ " " ++ next.title) ]) config.next

              else
                Nothing
            , if config.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (Controls.unsentLabel False) ])

              else
                Nothing
            , Maybe.map (\why -> div [ attribute "data-part" "refused", class "refused" ] [ text ("Not applied: " ++ why) ]) config.refused
            , Maybe.map (\line -> div [ attribute "data-part" "slots-line" ] [ text line ]) config.line
            ]
        )


{-| The field "Slots" with the number that holds, or else what the owner has
typed, had refused or has set, and why a number was not applied: the page's own
reason, else docket's. Nothing when the snapshot has no slots.
-}
viewSlots :
    { toMsg : Msg -> msg
    , held : Maybe Snapshot.Slots
    , set : { slots : Maybe Int, unsent : Bool }
    , refused : Maybe { slots : Int, why : String }
    }
    -> State
    -> Maybe (Html msg)
viewSlots config state =
    Maybe.map
        (\held ->
            let
                refused : Maybe { slots : Int, why : String }
                refused =
                    if state.slotsHeldBack then
                        Nothing

                    else
                        config.refused

                why : Maybe String
                why =
                    if state.slotsInvalid then
                        Just ("a whole number from 0 to " ++ String.fromInt held.cores)

                    else
                        Maybe.map .why refused

                number : Int
                number =
                    case refused of
                        Just { slots } ->
                            slots

                        Nothing ->
                            Maybe.withDefault held.number config.set.slots
            in
            slotsField
                { number = Maybe.withDefault (String.fromInt number) state.slotsTyped
                , cores = held.cores
                , unsent = config.set.unsent
                , refused = Maybe.map (\reason -> { why = reason, holds = held.number }) why
                , onType = SlotsTyped >> config.toMsg
                , onSet = SlotsSet held.cores >> config.toMsg
                }
        )
        config.held


{-| The labelled number field of the slots, with its range and the mark of a
number not yet sent. When a number was not applied, the field is marked invalid,
and why, with the number that holds, takes the range's place.
-}
slotsField :
    { number : String
    , cores : Int
    , unsent : Bool
    , refused : Maybe { why : String, holds : Int }
    , onType : String -> msg
    , onSet : String -> msg
    }
    -> Html msg
slotsField config =
    let
        highest : String
        highest =
            String.fromInt config.cores

        invalid : List (Attribute msg)
        invalid =
            if config.refused == Nothing then
                []

            else
                [ attribute "aria-invalid" "true" ]
    in
    div [ attribute "data-part" "slots" ]
        (List.filterMap identity
            [ Just
                (label []
                    [ text "Slots"
                    , input
                        (type_ "number"
                            :: Html.Attributes.min "0"
                            :: Html.Attributes.max highest
                            :: value config.number
                            :: onInput config.onType
                            :: on "change" (Decode.map config.onSet targetValue)
                            :: invalid
                        )
                        []
                    ]
                )
            , Just
                (case config.refused of
                    Just refused ->
                        span [ attribute "data-part" "refused", class "refused" ]
                            [ text ("Not applied: " ++ refused.why ++ ". " ++ String.fromInt refused.holds ++ " holds.") ]

                    Nothing ->
                        span [] [ text ("0 to " ++ highest) ]
                )
            , if config.unsent then
                Just (div [ attribute "data-part" "unsent", class "unsent" ] [ text (Controls.unsentLabel False) ])

              else
                Nothing
            ]
        )


{-| The backlog's field that narrows the listed beads to those with a label.
-}
findField : { words : String, onType : String -> msg } -> Html msg
findField config =
    input
        [ type_ "text"
        , attribute "data-part" "find"
        , attribute "aria-label" "Find by label"
        , placeholder "Find by label"
        , value config.words
        , onInput config.onType
        ]
        []


{-| What the backlog says when no bead has labels matching the words.
-}
nothingFound : String -> Html msg
nothingFound words =
    p [] [ text ("No bead has labels matching “" ++ words ++ "”") ]


{-| One project of the backlog: its name line, a button that folds it, over its
beads as trees grouped by epic, as Backlog.groups has them, or a line that says
there is none. A folded project is its name line alone. The id of
each bead and epic is a bead link, a ready one is marked "ready", and each has a
button that reads its priority and opens the choices. With an error the name is
over that sentence alone; a readyError's sentence stands over the beads. Each
bead and epic has a checkbox. A bead or epic in progress that sessionOf gives a
session has a button naming it. A project that takes no start says, under its
name, which folder it would have to be in. A bead whose id is in above is marked
as listed for a match under it, and while searching an epic with nothing listed
under it says nothing of that.
-}
backlogProject :
    { name : String
    , beads : List Backlog.Item
    , above : Set String
    , searching : Bool
    , error : Maybe String
    , readyError : Maybe String
    , cannotStartOutside : Maybe String
    , count : String
    , folded : Bool
    , onToggle : msg
    , rowId : String -> String
    , marksOf : String -> BeadMarks
    , tickOf : String -> BeadTick
    , onTick : String -> msg
    , onBead : String -> msg
    , onBeadHover : String -> RichView.Anchor -> msg
    , onBeadLeave : msg
    , onFocus : String -> msg
    , onOpenChoices : String -> msg
    , onChoose : String -> Int -> msg
    , sessionOf : String -> Maybe { label : String, onPress : msg }
    }
    -> Html msg
backlogProject config =
    let
        ( state, content ) =
            case config.error of
                Just why ->
                    ( "failed", [ backlogFailure why ] )

                Nothing ->
                    ( Controls.ifElse (List.isEmpty config.beads) "empty" "listed"
                    , List.filterMap (Maybe.map backlogFailure) [ config.readyError ]
                        ++ backlogBeads config
                    )

        cannotStart : List (Html msg)
        cannotStart =
            case config.cannotStartOutside of
                Just folder ->
                    [ p [ attribute "data-part" "cannot-start" ] [ text ("docket can start sessions only in a directory in " ++ folder) ] ]

                Nothing ->
                    []
    in
    section
        [ attribute "data-piece" "backlog-project"
        , attribute "data-state" state
        ]
        (h2 [] [ backlogHeader config ]
            :: Controls.ifElse config.folded [] (cannotStart ++ content)
        )


backlogHeader : { a | name : String, count : String, folded : Bool, onToggle : msg } -> Html msg
backlogHeader config =
    button
        [ attribute "data-part" "header"
        , type_ "button"
        , attribute "aria-expanded" (Controls.boolText (not config.folded))
        , onClick config.onToggle
        ]
        [ span [] [ text (Controls.ifElse config.folded "▸" "▾") ]
        , span [ attribute "data-part" "name" ] [ text config.name ]
        , span [ attribute "data-part" "count" ] [ text config.count ]
        ]


{-| Why bd could not read a project's beads, as the server words it.
-}
backlogFailure : String -> Html msg
backlogFailure why =
    p [ attribute "data-part" "failure" ] [ text why ]


backlogBeads : BeadConfig { a | beads : List Backlog.Item } msg -> List (Html msg)
backlogBeads config =
    if List.isEmpty config.beads then
        [ noUnclosedBeads [] ]

    else
        List.map (backlogGroup config) (Backlog.groups config)


{-| What the page knows of a listed bead beyond what bd does: whether it has the
focus, whether its priority choices are open, whether a change to it is not yet
sent and why the last one was refused.
-}
type alias BeadMarks =
    { focused : Bool
    , choosing : Bool
    , unsent : Bool
    , refused : Maybe String
    }


{-| Whether a listed bead is ticked, whether its checkbox can be used, and
whether docket can't send its id, which the checkbox then says.
-}
type alias BeadTick =
    { ticked : Bool
    , disabled : Bool
    , unsendable : Bool
    }


{-| What a bead's row or an epic's heading is drawn with.
-}
type alias BeadConfig a msg =
    { a
        | above : Set String
        , searching : Bool
        , rowId : String -> String
        , marksOf : String -> BeadMarks
        , tickOf : String -> BeadTick
        , onTick : String -> msg
        , onBead : String -> msg
        , onBeadHover : String -> RichView.Anchor -> msg
        , onBeadLeave : msg
        , onFocus : String -> msg
        , onOpenChoices : String -> msg
        , onChoose : String -> Int -> msg
        , sessionOf : String -> Maybe { label : String, onPress : msg }
    }


{-| A group: the "Awaiting use" or "No epic" heading over its lines, or a level 0
epic as the one line of a list of its own, so that a line's list depth is its
level + 1.
-}
backlogGroup : BeadConfig a msg -> Backlog.Group -> Html msg
backlogGroup config group =
    let
        headed : String -> List (Html msg) -> List (Html msg)
        headed heading lines =
            [ h3 [ attribute "data-part" "heading" ] [ text heading ], ul [] lines ]
    in
    div [ attribute "data-part" "group" ]
        (case group of
            Backlog.AwaitingUse beads ->
                headed ("Awaiting use (" ++ String.fromInt (List.length beads) ++ ")")
                    (List.map (\bead -> li [] [ backlogRow config bead ]) beads)

            Backlog.NoEpic nodes ->
                headed "No epic" (List.map (backlogItem config) nodes)

            Backlog.UnderEpic epic ->
                [ ul [] [ backlogItem config epic ] ]
        )


{-| A line of the tree: an epic's heading or a bead's row, then what stands
below it. The row does not hold what is below, so a press there is not a press
on the row.
-}
backlogItem : BeadConfig a msg -> Backlog.Node -> Html msg
backlogItem config (Backlog.Node bead under) =
    li []
        (if Backlog.isEpic bead then
            [ epicHeading config bead, belowEpic config under ]

         else if List.isEmpty under.below then
            [ backlogRow config bead ]

         else
            [ backlogRow config bead, listBelow config under.below ]
        )


{-| What stands below an epic. One left with no bead says how many await use, or
that it has none, which a search cannot tell.
-}
belowEpic : BeadConfig a msg -> { below : List Backlog.Node, awaiting : Int } -> Html msg
belowEpic config { below, awaiting } =
    if not (List.isEmpty below) then
        listBelow config below

    else if awaiting > 0 then
        p [ attribute "data-below" "" ] [ text (String.fromInt awaiting ++ " awaiting use") ]

    else if config.searching then
        listBelow config []

    else
        noUnclosedBeads [ attribute "data-below" "" ]


{-| The lines one level in from the one above them.
-}
listBelow : BeadConfig a msg -> List Backlog.Node -> Html msg
listBelow config below =
    ul [ attribute "data-below" "" ] (List.map (backlogItem config) below)


epicHeading : BeadConfig a msg -> Backlog.Item -> Html msg
epicHeading config epic =
    h3 (attribute "data-part" "heading" :: focusable config epic.id)
        ([ tickBox config epic.id
         , typeMark epic.kind
         , span [ attribute "data-part" "id" ] [ RichView.beadLink config epic.id [ text epic.id ] ]
         , span [ attribute "data-part" "title" ] [ text epic.title ]
         ]
            ++ readyMark epic
            ++ waitingTags epic
            ++ sessionButton config epic
            ++ backlogPriority config epic
        )


backlogRow : BeadConfig a msg -> Backlog.Item -> Html msg
backlogRow config bead =
    div (attribute "data-part" "bead" :: focusable config bead.id)
        ([ tickBox config bead.id
         , typeMark bead.kind
         , span [ attribute "data-part" "id" ] [ RichView.beadLink config bead.id [ text bead.id ] ]
         , span [ attribute "data-part" "title" ] [ text bead.title ]
         ]
            ++ readyMark bead
            ++ waitingTags bead
            ++ (span [ attribute "data-part" "status" ] [ text bead.status ]
                    :: sessionButton config bead
               )
            ++ backlogPriority config bead
        )


{-| A bead's type at the start of its line: its emoji, or a tag holding the
type's name when it has none.
-}
typeMark : String -> Html msg
typeMark kind =
    let
        ( shown, classes ) =
            case typeEmoji kind of
                Just emoji ->
                    ( emoji, [] )

                Nothing ->
                    ( kind, [ class "tag" ] )
    in
    span
        ([ attribute "data-part" "type"
         , attribute "role" "img"
         , attribute "aria-label" kind
         , Html.Attributes.title kind
         ]
            ++ classes
        )
        [ text shown ]


typeEmoji : String -> Maybe String
typeEmoji kind =
    case kind of
        "epic" ->
            Just "📦"

        "feature" ->
            Just "✨"

        "bug" ->
            Just "🐛"

        "task" ->
            Just "🔧"

        "chore" ->
            Just "🧹"

        "spike" ->
            Just "🔬"

        "story" ->
            Just "📖"

        "decision" ->
            Just "⚖️"

        "milestone" ->
            Just "🏁"

        _ ->
            Nothing


tickBox : BeadConfig a msg -> String -> Html msg
tickBox config beadId =
    let
        tick : BeadTick
        tick =
            config.tickOf beadId
    in
    input
        ([ type_ "checkbox"
         , attribute "aria-label" ("Select " ++ beadId)
         , checked tick.ticked
         , disabled tick.disabled
         , onClick (config.onTick beadId)
         ]
            ++ (if tick.unsendable then
                    [ title "docket can't send this id to a session" ]

                else
                    []
               )
        )
        []


{-| What lets a bead take the focus: a press on it, and the id it is scrolled to by.
-}
focusable : BeadConfig a msg -> String -> List (Attribute msg)
focusable config beadId =
    [ id (config.rowId beadId)
    , attribute "data-place" (Controls.ifElse (config.marksOf beadId).focused "focused" "none")
    , onClick (config.onFocus beadId)
    ]
        ++ (if Set.member beadId config.above then
                [ attribute "data-match" "above" ]

            else
                []
           )


readyMark : Backlog.Item -> List (Html msg)
readyMark bead =
    if bead.ready then
        [ span [ attribute "data-part" "ready" ] [ text "ready" ] ]

    else
        []


{-| The labels that say what a bead waits for, in the order its line shows them.
-}
waitingLabels : List String
waitingLabels =
    [ "triage", "needs-definition", "awaiting-use" ]


{-| A tag for each of the bead's labels that says what it waits for.
-}
waitingTags : Backlog.Item -> List (Html msg)
waitingTags bead =
    waitingLabels
        |> List.filter (\label -> List.member label bead.labels)
        |> List.map RichView.beadTag


{-| The button that names the session working on a bead in progress; a press on
it does not reach the line.
-}
sessionButton : BeadConfig a msg -> Backlog.Item -> List (Html msg)
sessionButton config bead =
    case ( bead.status, config.sessionOf bead.id ) of
        ( "in_progress", Just session ) ->
            [ button
                [ type_ "button"
                , attribute "data-part" "session"
                , attribute "aria-label" (session.label ++ ", on the Work tab")
                , stopPropagationOn "click" (Decode.succeed ( session.onPress, True ))
                ]
                [ text session.label ]
            ]

        _ ->
            []


{-| The bead's priority button, then its open choices and its marks.
-}
backlogPriority : BeadConfig a msg -> Backlog.Item -> List (Html msg)
backlogPriority config bead =
    let
        marks : BeadMarks
        marks =
            config.marksOf bead.id
    in
    priorityButton [ attribute "data-part" "priority" ] (config.onOpenChoices bead.id) ("P" ++ String.fromInt bead.priority)
        :: List.filterMap identity
            [ if marks.choosing then
                Just (priorityChoices (config.onChoose bead.id) bead.priority)

              else
                Nothing
            , if marks.unsent then
                Just (span [ attribute "data-part" "unsent" ] [ text "Not sent yet" ])

              else
                Nothing
            , Maybe.map (\why -> span [ attribute "data-part" "refused" ] [ text ("Not applied: " ++ why) ]) marks.refused
            ]


priorityChoices : (Int -> msg) -> Int -> Html msg
priorityChoices onChoose current =
    span [ attribute "data-part" "choices" ]
        (List.map
            (\priority ->
                priorityButton
                    (if priority == current then
                        [ attribute "aria-current" "true" ]

                     else
                        []
                    )
                    (onChoose priority)
                    (String.fromInt priority)
            )
            (List.range 0 4)
        )


{-| A button on a bead, whose press is not also a press on the bead.
-}
priorityButton : List (Attribute msg) -> msg -> String -> Html msg
priorityButton attributes onPress label_ =
    button
        (type_ "button" :: stopPropagationOn "click" (Decode.succeed ( onPress, True )) :: attributes)
        [ text label_ ]


noUnclosedBeads : List (Attribute msg) -> Html msg
noUnclosedBeads attributes =
    p attributes [ text "No unclosed beads" ]


{-| The unfolded entries of the holding list; nothing when none, as a page saved
before them.
-}
encodeUnfolded : List Backlog.Ref -> List ( String, Encode.Value )
encodeUnfolded unfolded =
    if List.isEmpty unfolded then
        []

    else
        [ ( "unfoldedHolding", Encode.list (beadRefFields >> Encode.object) unfolded ) ]

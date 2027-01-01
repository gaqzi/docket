module State.Changes.Start exposing (Pending, Refusal, Selection, State, Wait, canSend, close, confirmed, counting, decoder, empty, encode, fill, firstPrompt, follow, forReport, fromStorage, listed, loadWrites, open, openOn, openWith, pickMode, pickModel, pickProject, reply, restored, submit, tick, tickWithoutDirenv, toSend, typePrompt, unlisted, writes)

{-| The start of a claude session: what the form holds and the starts on their
way to docket, one after another. They wait apart from the owner's changes in
UnsentChanges and UnsentPriorities, are kept in the page's storage beside them
and are sent again after the same waits. Every function here is pure; the page
sends and stores what they return.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)
import State.Changes.Change as Change
import State.Changes.StartModel as StartModel
import State.Changes.UnsentChanges as UnsentChanges


{-| The form and its starts. A project or mode of "" is not chosen. made counts
the starts this page has submitted, and names them. wait is the start the form
shows and sends, queued the stored ones to send after it, and held the refused
ones, oldest first, that the form takes back one at a time. refused is docket's
reason against what the form holds. onForm is the refused start on beads that
the form shows: it stays stored as it was submitted, apart from what is typed
since, until the form is submitted again or opened on the ticked beads. A
refused plain start leaves storage once the form takes it back.

given is the prompt openWith last filled in, and kept that it has since shown
the form as it was, for a start not sent yet.

withoutDirenv is the form's tick "Start without direnv". startModel is the
model picked on the form, which the dropdown Model shows.

beads is Nothing for a plain start, else the ids of the beads the start is on,
held apart from the prompt. blank says that such a start was submitted without a
prompt.

-}
type alias State =
    { shown : Bool
    , project : String
    , mode : String
    , prompt : String
    , withoutDirenv : Bool
    , projects : Result String (List String)
    , refused : Maybe String
    , made : Int
    , wait : Maybe Wait
    , queued : List Pending
    , held : List Refusal
    , beads : Maybe (List String)
    , blank : Bool
    , onForm : Maybe Refusal
    , given : String
    , kept : Bool
    , startModel : String
    }


{-| The beads ticked on the backlog: the name a start takes for their project,
and their ids in the order the backlog shows them.
-}
type alias Selection =
    { project : String
    , beads : List String
    }


{-| A submitted start docket has not confirmed: out when seconds is 0, else to
be sent again after that many. A paused one was restored from a report and is
never sent.
-}
type alias Wait =
    { id : String
    , seconds : Int
    , failures : Int
    , paused : Bool
    }


{-| One start as it is sent and stored.
-}
type alias Pending =
    { id : String
    , project : String
    , mode : String
    , startModel : String
    , prompt : String
    , withoutDirenv : Bool
    , beads : Maybe (List String)
    }


{-| A refused start the page still holds, and docket's reason. A
paused one was restored from a report and is never written to storage.
-}
type alias Refusal =
    { start : Pending
    , why : String
    , paused : Bool
    }


empty : State
empty =
    { shown = False
    , project = ""
    , mode = ""
    , prompt = ""
    , withoutDirenv = False
    , projects = Ok []
    , refused = Nothing
    , made = 0
    , wait = Nothing
    , queued = []
    , held = []
    , beads = Nothing
    , blank = False
    , onForm = Nothing
    , given = ""
    , kept = False
    , startModel = StartModel.chosenAtFirst
    }


{-| The state of a page that finds this in storage: the first of the starts
waiting, the others queued behind it, the refused ones held and the form
hidden. With none waiting, the form is shown and takes back the oldest held
start.
-}
fromStorage : String -> State
fromStorage text =
    let
        state : State
        state =
            stored text
    in
    if state.wait == Nothing then
        takeBack state |> Maybe.withDefault state

    else
        state


{-| The writes to storage that loading a page over this causes: the removal of a
held plain start the form takes back.
-}
loadWrites : String -> List Encode.Value
loadWrites text =
    writes (stored text) (fromStorage text)


{-| The state holding what storage does, before the form takes any of it back.
-}
stored : String -> State
stored text =
    let
        entries : List Decode.Value
        entries =
            Decode.decodeString (Decode.list Decode.value) text
                |> Result.withDefault []

        held : List Refusal
        held =
            List.filterMap (Decode.decodeValue refusalDecoder >> Result.toMaybe) entries

        state : State
        state =
            { empty | held = held }
    in
    case
        entries
            |> List.filter (Decode.decodeValue refusalDecoder >> Result.toMaybe >> (==) Nothing)
            |> List.filterMap (Decode.decodeValue pendingDecoder >> Result.toMaybe)
    of
        first :: others ->
            waitingFor first { state | queued = others }

        [] ->
            state


{-| The state showing this start, about to be sent.
-}
waitingFor : Pending -> State -> State
waitingFor start state =
    { state
        | project = start.project
        , mode = start.mode
        , startModel = start.startModel
        , prompt = start.prompt
        , withoutDirenv = start.withoutDirenv
        , beads = start.beads
        , blank = False
        , kept = False
        , refused = Nothing
        , onForm = Nothing
        , wait = Just (firstAttempt start.id)
    }


firstAttempt : String -> Wait
firstAttempt id =
    { id = id, seconds = 0, failures = 0, paused = False }


{-| What to write to storage when the state goes from the first to the second.
A paused start never writes.
-}
writes : State -> State -> List Encode.Value
writes before after =
    if Maybe.map .paused after.wait == Just True then
        []

    else
        entryWrites (storedEntries before) (storedEntries after)


{-| What storage holds for this state, each under its id.
-}
storedEntries : State -> List ( String, Encode.Value )
storedEntries state =
    let
        unsent : List Pending
        unsent =
            case state.wait of
                Just wait ->
                    pending wait state :: state.queued

                Nothing ->
                    []
    in
    List.map (\start -> ( start.id, encodePending start )) unsent
        ++ ((Maybe.withDefault [] (Maybe.map List.singleton state.onForm) ++ state.held)
                |> List.filter (not << .paused)
                |> List.map (\refusal -> ( refusal.start.id, encodeRefusal refusal ))
           )


{-| The writes that turn what storedEntries gave before into what it gives
after.
-}
entryWrites : List ( String, Encode.Value ) -> List ( String, Encode.Value ) -> List Encode.Value
entryWrites before after =
    let
        old : Dict String String
        old =
            Dict.fromList (List.map (Tuple.mapSecond (Encode.encode 0)) before)

        kept : Set String
        kept =
            Set.fromList (List.map Tuple.first after)

        write : ( String, Encode.Value ) -> Maybe Encode.Value
        write ( id, entry ) =
            case Dict.get id old of
                Nothing ->
                    Just (Encode.object [ ( "add", entry ) ])

                Just was ->
                    if was == Encode.encode 0 entry then
                        Nothing

                    else
                        Just (Encode.object [ ( "replace", entry ) ])
    in
    List.filterMap write after
        ++ (before
                |> List.filter (\( id, _ ) -> not (Set.member id kept))
                |> List.map (\( id, _ ) -> Encode.object [ ( "remove", Encode.string id ) ])
           )


{-| Shows the form, as a plain one unless its start waits or docket refused what
it holds. A plain one with a blank prompt takes back the oldest held start.
-}
open : State -> State
open state =
    let
        shown : State
        shown =
            { state | shown = True, kept = False }
    in
    if state.wait /= Nothing || state.refused /= Nothing then
        shown

    else
        asPlain shown


{-| The form as a plain one, which takes back the oldest held start when its
prompt is blank.
-}
asPlain : State -> State
asPlain state =
    let
        plain : State
        plain =
            { state | beads = Nothing, blank = False }
    in
    if isBlank plain.prompt then
        takeBack plain |> Maybe.withDefault plain

    else
        plain


{-| Shows the form on these beads, keeping its text, mode and model and dropping
docket's refusal, whose start leaves storage. A waiting start is shown as it is.
-}
openOn : Selection -> State -> State
openOn selection state =
    if state.wait /= Nothing then
        { state | shown = True, kept = False }

    else
        { state
            | shown = True
            , kept = False
            , project = selection.project
            , beads = Just selection.beads
            , refused = Nothing
            , onForm = Nothing
            , blank = False
        }


{-| Shows the form on a plain start in the project with this first prompt,
keeping the mode and the model. A start not sent yet is never overwritten: while one waits,
is refused or is held the form is opened as open does, and one holding a prompt
of the owner's is shown as it is.
-}
openWith : { project : String, prompt : String } -> State -> State
openWith ready state =
    if state.wait /= Nothing || state.refused /= Nothing || not (List.isEmpty state.held) then
        keptAsItIs (open state)

    else if not (isBlank state.prompt) && state.prompt /= state.given then
        keptAsItIs { state | shown = True }

    else
        { state
            | shown = True
            , project = ready.project
            , prompt = ready.prompt
            , given = ready.prompt
            , beads = Nothing
            , blank = False
            , kept = False
        }


keptAsItIs : State -> State
keptAsItIs state =
    { state | kept = True }


{-| A form on beads takes the ones ticked now, and with none ticked keeps its
project. A plain form, a waiting one and one docket refused stay as they are.
-}
follow : Maybe Selection -> State -> State
follow selection state =
    if state.beads == Nothing || state.wait /= Nothing || state.refused /= Nothing then
        state

    else
        case selection of
            Just ticked ->
                { state | project = ticked.project, beads = Just ticked.beads }

            Nothing ->
                { state | beads = Just [] }


isBlank : String -> Bool
isBlank prompt =
    String.isEmpty (String.trim prompt)


{-| The form holding the oldest held start under its refusal; Nothing when none
is held.
-}
takeBack : State -> Maybe State
takeBack state =
    case state.held of
        ({ start, why } as refusal) :: later ->
            Just
                { state
                    | shown = True
                    , kept = False
                    , project = start.project
                    , mode = start.mode
                    , startModel = start.startModel
                    , prompt = start.prompt
                    , withoutDirenv = start.withoutDirenv
                    , beads = start.beads
                    , blank = False
                    , refused = Just why
                    , onForm =
                        if start.beads == Nothing then
                            Nothing

                        else
                            Just refusal
                    , wait = Nothing
                    , held = later
                }

        [] ->
            Nothing


{-| Closes the form, on Esc or its close button. With no start waiting, a blank
prompt and a start held, it also drops the refusal on the form, so that opening
it takes the oldest held start back. A refused start on beads goes back to the
end of the held ones.
-}
close : State -> State
close state =
    if state.wait == Nothing && isBlank state.prompt && not (List.isEmpty state.held) then
        { state
            | shown = False
            , kept = False
            , refused = Nothing
            , onForm = Nothing
            , held = state.held ++ Maybe.withDefault [] (Maybe.map List.singleton state.onForm)
        }

    else
        { state | shown = False, kept = False }


{-| Takes the answer to asking for the projects; a failure keeps a list already
held. The mode of the answer fills an empty choice, unless a start waits, which
is sent again as it was.
-}
listed : Result String { projects : List String, mode : String } -> State -> State
listed answer state =
    case answer of
        Ok { projects, mode } ->
            chooseMode mode { state | projects = Ok projects }

        Err why ->
            if unlisted state then
                { state | projects = Err why }

            else
                state


{-| Picks this mode when none is chosen.
-}
chooseMode : String -> State -> State
chooseMode mode state =
    if String.isEmpty state.mode then
        pickMode mode state

    else
        state


{-| Whether there are no projects to choose from.
-}
unlisted : State -> Bool
unlisted state =
    List.isEmpty (Result.withDefault [] state.projects)


pickProject : String -> State -> State
pickProject project state =
    unlessWaiting { state | project = project } state


pickMode : String -> State -> State
pickMode mode state =
    unlessWaiting { state | mode = mode } state


pickModel : String -> State -> State
pickModel model state =
    unlessWaiting { state | startModel = model } state


typePrompt : String -> State -> State
typePrompt prompt state =
    unlessWaiting { state | prompt = prompt, blank = False } state


{-| Ticks or unticks "Start without direnv".
-}
tickWithoutDirenv : Bool -> State -> State
tickWithoutDirenv ticked state =
    unlessWaiting { state | withoutDirenv = ticked } state


{-| Puts a first prompt that was kept ready on the form, in its project when
that is among the projects. A prompt that already begins with the ready text is
left as it is. Else the ready text goes first, as a command runs only from the
start of a prompt, and what the form held goes below it, without the whole
copies of the ready text. An edited copy is not one, and stays.
-}
fill : { a | project : String, prompt : String } -> State -> State
fill ready state =
    let
        project : String
        project =
            if List.member ready.project (Result.withDefault [] state.projects) then
                ready.project

            else
                state.project

        prompt : String
        prompt =
            if String.startsWith ready.prompt state.prompt then
                state.prompt

            else
                let
                    besides : String
                    besides =
                        if String.contains ready.prompt state.prompt then
                            String.trim (String.replace ready.prompt "" state.prompt)

                        else
                            state.prompt
                in
                if isBlank besides then
                    ready.prompt

                else
                    ready.prompt ++ "\n\n" ++ besides
    in
    unlessWaiting { state | project = project, prompt = prompt, blank = False } state


{-| The changed state, or the held one while its start waits.
-}
unlessWaiting : State -> State -> State
unlessWaiting changed held =
    if held.wait == Nothing then
        changed

    else
        held


{-| Submits what the form holds; returns the state and the start to send now,
none while one already waits or with no bead left to start on. A start on beads
with a blank prompt is not sent either, and the form says so.
-}
submit : String -> State -> ( State, Maybe Pending )
submit page state =
    if state.wait /= Nothing || state.beads == Just [] then
        ( state, Nothing )

    else if state.beads /= Nothing && isBlank state.prompt then
        ( { state | blank = True }, Nothing )

    else
        let
            made : Int
            made =
                state.made + 1

            next : State
            next =
                { state
                    | made = made
                    , refused = Nothing
                    , onForm = Nothing
                    , blank = False
                    , kept = False
                    , wait = Just (firstAttempt (page ++ ":s" ++ String.fromInt made))
                }
        in
        ( next, toSend next )


{-| The waiting start to send without waiting longer.
-}
toSend : State -> Maybe Pending
toSend state =
    case state.wait of
        Just wait ->
            if wait.paused || wait.seconds > 0 then
                Nothing

            else
                Just (pending wait state)

        Nothing ->
            Nothing


{-| The start this answer confirms: the one waiting under the id, when docket
took it.
-}
confirmed : String -> Change.Reply -> State -> Maybe Pending
confirmed id outcome state =
    case ( state.wait, outcome ) of
        ( Just wait, Change.Landed _ ) ->
            if wait.id == id then
                Just (pending wait state)

            else
                Nothing

        _ ->
            Nothing


{-| Takes docket's answer to the attempt under this id. A confirmed or refused
start makes way for the next queued one. A refusal opens the form and holds the
start with docket's reason. With none queued, the form takes back the oldest
held start, or empties and closes. Nothing when no start waits under the id.
-}
reply : String -> Change.Reply -> State -> Maybe State
reply id outcome state =
    case state.wait of
        Just wait ->
            if wait.id /= id then
                Nothing

            else
                Just
                    (case outcome of
                        Change.Landed _ ->
                            answered state

                        Change.Refused why ->
                            answered
                                { state
                                    | shown = True
                                    , held = state.held ++ [ { start = pending wait state, why = why, paused = False } ]
                                }

                        Change.Failed ->
                            { state | wait = Just { wait | failures = wait.failures + 1, seconds = UnsentChanges.retryWait (wait.failures + 1) } }
                    )

        Nothing ->
            Nothing


{-| The state once the waiting start is confirmed or refused.
-}
answered : State -> State
answered state =
    case state.queued of
        next :: others ->
            waitingFor next { state | queued = others }

        [] ->
            takeBack state
                |> Maybe.withDefault { empty | projects = state.projects, made = state.made }


{-| Counts down one second; returns the start to send again when the wait ends.
-}
tick : State -> ( State, Maybe Pending )
tick state =
    case state.wait of
        Just wait ->
            if wait.paused || wait.seconds == 0 then
                ( state, Nothing )

            else
                let
                    next : State
                    next =
                        { state | wait = Just { wait | seconds = wait.seconds - 1 } }
                in
                ( next, toSend next )

        Nothing ->
            ( state, Nothing )


{-| Whether a wait is counting down, so that the page ticks it.
-}
counting : State -> Bool
counting state =
    case state.wait of
        Just wait ->
            not wait.paused && wait.seconds > 0

        Nothing ->
            False


{-| The state as a filed report holds it: a reason of several lines keeps its
first line, without a colon at its end. The other lines can be what a load
printed, secrets included.
-}
forReport : State -> State
forReport state =
    let
        summary : String -> String
        summary why =
            case String.lines why of
                first :: _ :: _ ->
                    if String.endsWith ":" first then
                        String.dropRight 1 first

                    else
                        first

                _ ->
                    why

        summarised : Refusal -> Refusal
        summarised refusal =
            { refusal | why = summary refusal.why }
    in
    { state
        | refused = Maybe.map summary state.refused
        , held = List.map summarised state.held
        , onForm = Maybe.map summarised state.onForm
    }


{-| A report's saved state on the live page: shown as saved, its starts paused,
and numbering new starts as the live page does.
-}
restored : State -> State -> State
restored live saved =
    { saved
        | made = live.made
        , wait = Maybe.map (\wait -> { wait | paused = True }) saved.wait
        , held = List.map (\refusal -> { refusal | paused = True }) saved.held
        , onForm = Maybe.map (\refusal -> { refusal | paused = True }) saved.onForm
    }


pending : Wait -> State -> Pending
pending wait state =
    { id = wait.id, project = state.project, mode = state.mode, startModel = state.startModel, prompt = state.prompt, withoutDirenv = state.withoutDirenv, beads = state.beads }


{-| Whether a bead id may go into a first prompt: an ASCII letter or digit, then
any of those, dots, underscores and hyphens. Any other could carry instructions
of its own.
-}
canSend : String -> Bool
canSend beadId =
    case String.uncons beadId of
        Just ( first, rest ) ->
            Char.isAlphaNum first && String.all (\c -> Char.isAlphaNum c || List.member c [ '.', '_', '-' ]) rest

        Nothing ->
            False


{-| The first prompt a start is posted with: the owner's text, followed for a
start on beads with any by a blank line and their ids.
-}
firstPrompt : Pending -> String
firstPrompt start =
    case start.beads of
        Just ((_ :: _) as ids) ->
            start.prompt ++ "\n\nBeads: " ++ String.join ", " ids

        _ ->
            start.prompt


{-| The start as stored. It has none of a change's fields, so UnsentChanges and
UnsentPriorities skip it.
-}
encodePending : Pending -> Encode.Value
encodePending start =
    Encode.object (pendingFields start)


pendingFields : Pending -> List ( String, Encode.Value )
pendingFields start =
    [ ( "id", Encode.string start.id )
    , ( "start"
      , Encode.object
            ([ ( "project", Encode.string start.project )
             , ( "mode", Encode.string start.mode )
             , ( "model", Encode.string start.startModel )
             , ( "prompt", Encode.string start.prompt )
             ]
                ++ withoutDirenvFields start.withoutDirenv
                ++ beadsFields start.beads
            )
      )
    ]


{-| The tick "Start without direnv" as stored; nothing when unticked.
-}
withoutDirenvFields : Bool -> List ( String, Encode.Value )
withoutDirenvFields ticked =
    if ticked then
        [ ( "withoutDirenv", Encode.bool True ) ]

    else
        []


{-| Reads what withoutDirenvFields wrote among the fields found by the decoder
that at makes.
-}
withoutDirenvDecoder : (Decoder Bool -> Decoder Bool) -> Decoder Bool
withoutDirenvDecoder at =
    Decode.oneOf [ at Decode.bool, Decode.succeed False ]


{-| The ids of a start on beads; nothing for a plain one.
-}
beadsFields : Maybe (List String) -> List ( String, Encode.Value )
beadsFields beads =
    case beads of
        Just ids ->
            [ ( "beads", Encode.list Encode.string ids ) ]

        Nothing ->
            []


{-| A held start as stored: its pending form with docket's reason.
-}
encodeRefusal : Refusal -> Encode.Value
encodeRefusal refusal =
    Encode.object
        (pendingFields refusal.start
            ++ ( "refused", Encode.string refusal.why )
            :: (if refusal.paused then
                    [ ( "paused", Encode.bool True ) ]

                else
                    []
               )
        )


pendingDecoder : Decoder Pending
pendingDecoder =
    Decode.map7 Pending
        (Decode.field "id" Decode.string)
        (Decode.at [ "start", "project" ] Decode.string)
        (Decode.at [ "start", "mode" ] Decode.string)
        (modelDecoder (Decode.at [ "start", "model" ]))
        (Decode.at [ "start", "prompt" ] Decode.string)
        (withoutDirenvDecoder (Decode.at [ "start", "withoutDirenv" ]))
        (Decode.maybe (Decode.at [ "start", "beads" ] beadsDecoder))


{-| Reads the model of a start among the fields found by the decoder that at
makes; a start saved before it had one is on the model chosen at first.
-}
modelDecoder : (Decoder String -> Decoder String) -> Decoder String
modelDecoder at =
    Decode.oneOf [ at Decode.string, Decode.succeed StartModel.chosenAtFirst ]


{-| The stored or reported ids of a start, without those that may not be sent.
-}
beadsDecoder : Decoder (List String)
beadsDecoder =
    Decode.map (List.filter canSend) (Decode.list Decode.string)


refusalDecoder : Decoder Refusal
refusalDecoder =
    Decode.map3 Refusal
        pendingDecoder
        (Decode.field "refused" Decode.string)
        (Decode.oneOf [ Decode.field "paused" Decode.bool, Decode.succeed False ])


{-| The state; Nothing when it holds nothing, as a page saved before it.
-}
encode : State -> Maybe Encode.Value
encode state =
    if state == empty then
        Nothing

    else
        Just
            (Encode.object
                ([ ( "shown", Encode.bool state.shown )
                 , ( "project", Encode.string state.project )
                 , ( "mode", Encode.string state.mode )
                 , ( "model", Encode.string state.startModel )
                 , ( "prompt", Encode.string state.prompt )
                 , case state.projects of
                    Ok projects ->
                        ( "projects", Encode.list Encode.string projects )

                    Err why ->
                        ( "unlisted", Encode.string why )
                 , ( "made", Encode.int state.made )
                 ]
                    ++ (state.refused |> Maybe.map (\why -> [ ( "refused", Encode.string why ) ]) |> Maybe.withDefault [])
                    ++ (state.wait |> Maybe.map (\wait -> [ ( "wait", encodeWait wait ) ]) |> Maybe.withDefault [])
                    ++ (if List.isEmpty state.queued then
                            []

                        else
                            [ ( "queued", Encode.list encodePending state.queued ) ]
                       )
                    ++ (if List.isEmpty state.held then
                            []

                        else
                            [ ( "held", Encode.list encodeRefusal state.held ) ]
                       )
                    ++ (state.onForm |> Maybe.map (\refusal -> [ ( "onForm", encodeRefusal refusal ) ]) |> Maybe.withDefault [])
                    ++ (if state.given == "" then
                            []

                        else
                            [ ( "given", Encode.string state.given ) ]
                       )
                    ++ (if state.kept then
                            [ ( "kept", Encode.bool True ) ]

                        else
                            []
                       )
                    ++ withoutDirenvFields state.withoutDirenv
                    ++ beadsFields state.beads
                    ++ (if state.blank then
                            [ ( "blank", Encode.bool True ) ]

                        else
                            []
                       )
                )
            )


encodeWait : Wait -> Encode.Value
encodeWait wait =
    Encode.object
        [ ( "id", Encode.string wait.id )
        , ( "seconds", Encode.int wait.seconds )
        , ( "failures", Encode.int wait.failures )
        , ( "paused", Encode.bool wait.paused )
        ]


decoder : Decoder State
decoder =
    Decode.map8 (\shown project mode prompt -> \projects refused made wait -> \withoutDirenv -> State shown project mode prompt withoutDirenv projects refused made wait)
        (Decode.field "shown" Decode.bool)
        (Decode.field "project" Decode.string)
        (Decode.field "mode" Decode.string)
        (Decode.field "prompt" Decode.string)
        (Decode.oneOf
            [ Decode.map Ok (Decode.field "projects" (Decode.list Decode.string))
            , Decode.map Err (Decode.field "unlisted" Decode.string)
            ]
        )
        (Decode.maybe (Decode.field "refused" Decode.string))
        (Decode.field "made" Decode.int)
        (Decode.maybe (Decode.field "wait" waitDecoder))
        |> Decode.map2 (|>)
            (withoutDirenvDecoder (Decode.field "withoutDirenv"))
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "queued" (Decode.list pendingDecoder), Decode.succeed [] ])
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "held" (Decode.list refusalDecoder), Decode.succeed [] ])
        |> Decode.map2 (|>)
            (Decode.maybe (Decode.field "beads" beadsDecoder))
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "blank" Decode.bool, Decode.succeed False ])
        |> Decode.map2 (|>)
            (Decode.maybe (Decode.field "onForm" refusalDecoder))
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "given" Decode.string, Decode.succeed "" ])
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "kept" Decode.bool, Decode.succeed False ])
        |> Decode.map2 (|>)
            (modelDecoder (Decode.field "model"))


waitDecoder : Decoder Wait
waitDecoder =
    Decode.map4 Wait
        (Decode.field "id" Decode.string)
        (Decode.field "seconds" Decode.int)
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)

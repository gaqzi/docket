module Start exposing (Pending, Refusal, State, Wait, close, counting, decoder, empty, encode, fromStorage, listed, loadWrites, open, pickMode, pickProject, reply, restored, submit, tick, toSend, typePrompt, unlisted, writes)

{-| The start of a claude session: what the form holds and the starts on their
way to docket, one after another. They wait apart from the owner's changes in
Sync and Priorities, are kept in the page's storage beside them and are sent
again after the same waits. Every function here is pure; the page sends and
stores what they return.
-}

import Dict exposing (Dict)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Set exposing (Set)
import Sync


{-| The form and its starts. A project or mode of "" is not chosen. made counts
the starts this page has submitted, and names them. wait is the start the form
shows and sends, queued the stored ones to send after it, and held the refused
ones, oldest first, that the form takes back one at a time.
-}
type alias State =
    { shown : Bool
    , project : String
    , mode : String
    , prompt : String
    , projects : Result String (List String)
    , refused : Maybe String
    , made : Int
    , wait : Maybe Wait
    , queued : List Pending
    , held : List Refusal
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
    , prompt : String
    }


{-| A refused start the form has not yet taken back, and docket's reason. A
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
    , projects = Ok []
    , refused = Nothing
    , made = 0
    , wait = Nothing
    , queued = []
    , held = []
    }


{-| The state of a page that finds this in storage: the first start among the
entries waiting, the others queued behind it, the refused ones held and the form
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
held start the form takes back.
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
        , prompt = start.prompt
        , refused = Nothing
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


{-| The entries storage holds for this state, each under its id.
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
        ++ (state.held
                |> List.filter (not << .paused)
                |> List.map (\refusal -> ( refusal.start.id, encodeRefusal refusal ))
           )


{-| The writes that turn the first stored entries into the second.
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


{-| Shows the form. One with no start waiting and no refusal on it, as closing it on a
blank prompt leaves it, takes back the oldest held start.
-}
open : State -> State
open state =
    let
        shown : State
        shown =
            { state | shown = True }
    in
    if state.wait == Nothing && state.refused == Nothing then
        takeBack shown |> Maybe.withDefault shown

    else
        shown


{-| The form holding the oldest held start under its refusal; Nothing when none
is held.
-}
takeBack : State -> Maybe State
takeBack state =
    case state.held of
        { start, why } :: later ->
            Just
                { state
                    | shown = True
                    , project = start.project
                    , mode = start.mode
                    , prompt = start.prompt
                    , refused = Just why
                    , wait = Nothing
                    , held = later
                }

        [] ->
            Nothing


{-| Closes the form, on Esc or its close button. With no start waiting, a blank
prompt and a start held, it also drops the refusal on the form, so that opening
it takes the oldest held start back.
-}
close : State -> State
close state =
    if state.wait == Nothing && String.isEmpty (String.trim state.prompt) && not (List.isEmpty state.held) then
        { state | shown = False, refused = Nothing }

    else
        { state | shown = False }


{-| Takes the answer to asking for the projects; a failure keeps a list already
held.
-}
listed : Result String (List String) -> State -> State
listed projects state =
    case ( projects, state.projects ) of
        ( Err _, Ok (_ :: _) ) ->
            state

        _ ->
            { state | projects = projects }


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


typePrompt : String -> State -> State
typePrompt prompt state =
    unlessWaiting { state | prompt = prompt } state


{-| The changed state, or the held one while its start waits.
-}
unlessWaiting : State -> State -> State
unlessWaiting changed held =
    if held.wait == Nothing then
        changed

    else
        held


{-| Submits what the form holds; returns the state and the start to send now,
none while one already waits.
-}
submit : String -> State -> ( State, Maybe Pending )
submit page state =
    if state.wait /= Nothing then
        ( state, Nothing )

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


{-| Takes docket's answer to the attempt under this id. A confirmed or refused
start makes way for the next queued one. A refusal opens the form and holds the
start with docket's reason. With none queued, the form takes back the oldest
held start, or empties and closes. Nothing when no start waits under the id.
-}
reply : String -> Sync.Reply -> State -> Maybe State
reply id outcome state =
    case state.wait of
        Just wait ->
            if wait.id /= id then
                Nothing

            else
                Just
                    (case outcome of
                        Sync.Landed _ ->
                            answered state

                        Sync.Refused why ->
                            answered
                                { state
                                    | shown = True
                                    , held = state.held ++ [ { start = pending wait state, why = why, paused = False } ]
                                }

                        Sync.Failed ->
                            { state | wait = Just { wait | failures = wait.failures + 1, seconds = Sync.retryWait (wait.failures + 1) } }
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


{-| A report's saved state on the live page: shown as saved, its starts paused,
and numbering new starts as the live page does.
-}
restored : State -> State -> State
restored live saved =
    { saved
        | made = live.made
        , wait = Maybe.map (\wait -> { wait | paused = True }) saved.wait
        , held = List.map (\refusal -> { refusal | paused = True }) saved.held
    }


pending : Wait -> State -> Pending
pending wait state =
    { id = wait.id, project = state.project, mode = state.mode, prompt = state.prompt }


{-| The stored entry. It has none of a change's fields, so Sync and Priorities
skip it.
-}
encodePending : Pending -> Encode.Value
encodePending start =
    Encode.object (pendingFields start)


pendingFields : Pending -> List ( String, Encode.Value )
pendingFields start =
    [ ( "id", Encode.string start.id )
    , ( "start"
      , Encode.object
            [ ( "project", Encode.string start.project )
            , ( "mode", Encode.string start.mode )
            , ( "prompt", Encode.string start.prompt )
            ]
      )
    ]


{-| The stored entry of a held start: its pending one with docket's reason.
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
    Decode.map4 Pending
        (Decode.field "id" Decode.string)
        (Decode.at [ "start", "project" ] Decode.string)
        (Decode.at [ "start", "mode" ] Decode.string)
        (Decode.at [ "start", "prompt" ] Decode.string)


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
    Decode.map8 State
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
            (Decode.oneOf [ Decode.field "queued" (Decode.list pendingDecoder), Decode.succeed [] ])
        |> Decode.map2 (|>)
            (Decode.oneOf [ Decode.field "held" (Decode.list refusalDecoder), Decode.succeed [] ])


waitDecoder : Decoder Wait
waitDecoder =
    Decode.map4 Wait
        (Decode.field "id" Decode.string)
        (Decode.field "seconds" Decode.int)
        (Decode.field "failures" Decode.int)
        (Decode.field "paused" Decode.bool)

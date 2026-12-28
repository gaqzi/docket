module Sessions.Rename exposing
    ( Context
    , Msg(..)
    , Naming
    , RenameBox
    , State
    , closeGoneRenameBox
    , decoder
    , encodeRenameBox
    , initial
    , nameParts
    , namingOf
    , renameBoxKey
    , renameButton
    , reportStep
    , unnamed
    , update
    )

{-| Renaming a session from its stack or its Work line: the open box, what its
messages do to it, how it is saved and what a stack and a line show of a name.
It sends nothing itself: the rename is returned as an effect.
-}

import Connection.Effect exposing (Effect(..))
import Html exposing (Html, button, div, input, span, text)
import Html.Attributes exposing (attribute, class, id, type_, value)
import Html.Events exposing (onClick, onInput)
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (ShiftKey, onEnterOrEsc, unsentLabel)
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.ShownSnapshot exposing (calledNow)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot exposing (Snapshot)


type alias State =
    Maybe RenameBox


initial : State
initial =
    Nothing


{-| The open rename box: the session, the project of its Work line, "" for its
stack, and the text.
-}
type alias RenameBox =
    { session : String
    , project : String
    , text : String
    }


type Msg
    = RenamePressed String String -- the session and the project of the line, "" from a stack
    | RenameTyped String
    | RenameSubmitted
    | RenameCancelled


{-| What renaming reads and does not own. workLabel is the name on the
session's Work line.
-}
type alias Context =
    { board : Snapshot
    , sync : UnsentChanges.Queue
    , workLabel : String -> Maybe String
    }


update : Context -> Msg -> State -> ( State, List (Effect Msg) )
update context msg state =
    case msg of
        RenamePressed session project ->
            ( Just { session = session, project = project, text = shownName context { session = session, project = project } }
            , [ Do (Ports.selectFocus "rename-box-field") ]
            )

        RenameTyped typedName ->
            ( Maybe.map (\box -> { box | text = typedName }) state, [] )

        RenameSubmitted ->
            case submission context state of
                Just TooLong ->
                    ( state, [] )

                Just (NewName renamed) ->
                    ( Nothing, [ Made (Change.draft (Change.Rename renamed)) ] )

                _ ->
                    ( Nothing, [] )

        RenameCancelled ->
            ( Nothing, [] )


reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        RenamePressed _ _ ->
            ReportStep.Listed "RenamePressed"

        RenameTyped _ ->
            ReportStep.Typing "RenameTyped"

        RenameSubmitted ->
            ReportStep.Listed "RenameSubmitted"

        RenameCancelled ->
            ReportStep.Listed "RenameCancelled"


{-| What Shift is remembered under for the rename box; no card has this id.
-}
renameBoxKey : String
renameBoxKey =
    "rename"


{-| What the session's stack, or with a project its Work line there, shows of
its name. The refusal of a former id of the session shows too.
-}
namingOf : (Msg -> msg) -> Context -> Maybe (ShiftKey msg) -> State -> { session : String, project : String } -> String -> Naming msg
namingOf toMsg context shift state place name =
    { name = name
    , onRename =
        if renamable context place.session then
            Just (toMsg (RenamePressed place.session place.project))

        else
            Nothing
    , box =
        state
            |> Maybe.andThen
                (\box ->
                    if box.session == place.session && box.project == place.project then
                        Just
                            { text = box.text
                            , onType = RenameTyped >> toMsg
                            , onSave = toMsg RenameSubmitted
                            , onCancel = toMsg RenameCancelled
                            , shift = shift
                            }

                    else
                        Nothing
                )
    , unsent = UnsentChanges.renameUnsent place.session context.sync
    , refused =
        Refusals.refusedRenames (UnsentChanges.refusals context.sync)
            |> List.filter (\r -> place.session == r.session || (place.project /= "" && place.session == Snapshot.lineId context.board.running r.session))
            |> List.head
            |> Maybe.map (\r -> { why = r.why, typed = r.typed })
    }


{-| Whether docket takes a message for the session, and no remove of it is
pending or taken.
-}
renamable : Context -> String -> Bool
renamable context session =
    List.any (\r -> r.session == session && r.takesMessages) context.board.running
        && List.all (\r -> r.refused /= Nothing) (RemovedSessions.removalsOf context.board.running (RemovedSessions.removals context.board (UnsentChanges.contents context.sync)) session)


{-| The name the page shows for the session on its stack, or with a project on
its Work line.
-}
shownName : Context -> { a | session : String, project : String } -> String
shownName context place =
    let
        shown : Maybe String
        shown =
            if place.project == "" then
                context.board.sessions
                    |> List.filter (\s -> s.session == place.session)
                    |> List.head
                    |> Maybe.map (calledNow context)

            else
                context.workLabel place.session
    in
    Maybe.withDefault place.session shown


{-| What submitting the open rename box does: nothing new, for an empty name or
the one shown; nothing yet, for one that is too long; or that rename.
-}
type Submission
    = NothingNew
    | TooLong
    | NewName { session : String, name : String, old : String, project : String }


submission : Context -> State -> Maybe Submission
submission context state =
    state
        |> Maybe.map
            (\box ->
                let
                    typedName : String
                    typedName =
                        String.trim box.text

                    old : String
                    old =
                        shownName context box
                in
                if typedName == "" || typedName == String.trim old then
                    NothingNew

                else if nameTooLong typedName then
                    TooLong

                else
                    NewName { session = box.session, name = typedName, old = old, project = box.project }
            )


{-| Closes the rename box whose stack or Work line the page no longer shows.
-}
closeGoneRenameBox : (String -> Bool) -> (RenameBox -> Bool) -> State -> State
closeGoneRenameBox hasStack hasLine state =
    let
        shows : RenameBox -> Bool
        shows box =
            if box.project == "" then
                hasStack box.session

            else
                hasLine box
    in
    if Maybe.map shows state == Just False then
        Nothing

    else
        state


{-| Nothing is written when the box is not open.
-}
encodeRenameBox : State -> List ( String, Encode.Value )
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


{-| The box of a saved page; a page saved with none opens none.
-}
decoder : Decoder State
decoder =
    Decode.maybe (Decode.field "renameBox" renameBoxDecoder)


renameBoxDecoder : Decoder RenameBox
renameBoxDecoder =
    Decode.map3 RenameBox
        (Decode.field "session" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "text" Decode.string)


{-| What a session's stack or Work line shows of its name: the name; with
`onRename`, the Rename button; with `box`, the box in the name's place; that the
page has yet to send a new name; and why docket refused one, with what was typed.
-}
type alias Naming msg =
    { name : String
    , onRename : Maybe msg
    , box : Maybe { text : String, onType : String -> msg, onSave : msg, onCancel : msg, shift : Maybe (ShiftKey msg) }
    , unsent : Bool
    , refused : Maybe { why : String, typed : String }
    }


{-| A name with nothing to do with renaming.
-}
unnamed : String -> Naming msg
unnamed name =
    { name = name, onRename = Nothing, box = Nothing, unsent = False, refused = Nothing }


{-| Whether the name, without the white space around it, is over 100 code points.
-}
nameTooLong : String -> Bool
nameTooLong name =
    List.length (String.toList (String.trim name)) > 100


{-| The given element of the name, or the box in its place, then the marks. The
box stays first, so that the marks coming and going leave it the cursor.
-}
nameParts : Html msg -> Naming msg -> List (Html msg)
nameParts element naming =
    Maybe.withDefault element (Maybe.map (nameBox naming.name) naming.box)
        :: List.filterMap identity
            [ if naming.unsent then
                Just (span [ attribute "data-part" "unsent", class "unsent" ] [ text (unsentLabel False) ])

              else
                Nothing
            , Maybe.map
                (\refused ->
                    div [ attribute "data-part" "rename-refused", class "refused" ]
                        [ div [] [ text ("Not renamed: " ++ refused.why) ]
                        , div [] [ text ("Name typed: " ++ refused.typed) ]
                        ]
                )
                naming.refused
            ]


{-| The Rename button; none while the box is open.
-}
renameButton : Naming msg -> List (Html msg)
renameButton naming =
    case ( naming.onRename, naming.box ) of
        ( Just onRename, Nothing ) ->
            [ button
                [ attribute "data-part" "rename-button"
                , type_ "button"
                , attribute "aria-label" ("Rename " ++ naming.name)
                , onClick onRename
                ]
                [ text "Rename" ]
            ]

        _ ->
            []


{-| The one-line box a new name is typed in, with Save and Cancel. Enter saves,
as onPlainEnter has it, and Esc cancels.
-}
nameBox : String -> { text : String, onType : String -> msg, onSave : msg, onCancel : msg, shift : Maybe (ShiftKey msg) } -> Html msg
nameBox name box =
    div [ attribute "data-part" "rename-box" ]
        ([ input
            ([ id "rename-box-field"
             , attribute "aria-label" ("New name for " ++ name)
             , attribute "autocomplete" "off"
             , value box.text
             , onInput box.onType
             ]
                ++ onEnterOrEsc box.shift box.onSave box.onCancel
            )
            []
         , button [ attribute "data-part" "save", type_ "button", onClick box.onSave ] [ text "Save" ]
         , button [ attribute "data-part" "cancel", type_ "button", onClick box.onCancel ] [ text "Cancel" ]
         ]
            ++ (if nameTooLong box.text then
                    [ span [ attribute "data-part" "rename-limit" ] [ text "at most 100 characters" ] ]

                else
                    []
               )
        )

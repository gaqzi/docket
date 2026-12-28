module Sessions.LastMessages exposing
    ( LastMessages
    , Msg(..)
    , State
    , decoder
    , encodeOpenMessages
    , firstPromptOf
    , forgetFirstPrompts
    , initial
    , lastMessagesOf
    , messageEvents
    , reportStep
    , stillIdle
    , update
    , workIdle
    )

{-| The folded messages of a session: an idle session's last messages under its
Work line and the first prompt on its stack. Which are open, what the fold's
message does to that, how it is saved and how a message is drawn.
-}

import Connection.Effect exposing (Effect)
import Html exposing (Html, details, div, span, summary, text)
import Html.Attributes exposing (attribute, class)
import Html.Events exposing (on)
import Html.Lazy
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Controls exposing (openAttributes, toggledOpen)
import Kit.ReportStep as ReportStep
import Kit.RichText as RichText exposing (Inline)
import Kit.RichView exposing (FoldEvent(..), LinkEvent, Links, eventLinks, fromFoldEvent, plainText, richText, viewInlines)
import Set exposing (Set)
import State.Snapshot exposing (Session, Snapshot)


{-| The open messages: each a session and which of its messages.
-}
type alias State =
    Set ( String, String )


initial : State
initial =
    Set.empty


type Msg
    = LastMessageToggled String String Bool


update : Msg -> State -> ( State, List (Effect Msg) )
update (LastMessageToggled session part isOpen) state =
    if isOpen then
        ( Set.insert ( session, part ) state, [] )

    else
        ( Set.remove ( session, part ) state, [] )


reportStep : Msg -> ReportStep.Step
reportStep (LastMessageToggled _ _ _) =
    ReportStep.Listed "LastMessageToggled"


{-| The first prompt of a session docket started, with whether it is open and
the message of its fold.
-}
firstPromptOf : (Msg -> msg) -> State -> String -> String -> { text : String, open : Bool, onToggle : Bool -> msg }
firstPromptOf toMsg state session prompt =
    { text = prompt
    , open = Set.member ( session, "first-prompt" ) state
    , onToggle = LastMessageToggled session "first-prompt" >> toMsg
    }


{-| The saved open messages; a page saved before them has none.
-}
decoder : Decoder State
decoder =
    Decode.oneOf
        [ Decode.field "openMessages"
            (Decode.map Set.fromList
                (Decode.list (Decode.map2 Tuple.pair (Decode.field "session" Decode.string) (Decode.field "part" Decode.string)))
            )
        , Decode.succeed Set.empty
        ]


{-| The open messages of sessions; nothing when none is open, as a page saved
before them.
-}
encodeOpenMessages : State -> List ( String, Encode.Value )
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


{-| The open messages of the sessions that the snapshot shows still idle, so
that the messages of a later idle time start folded. An open first prompt stays
whatever the session does; `forgetFirstPrompts` drops it.
-}
stillIdle : Snapshot -> State -> State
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
forgetFirstPrompts : (String -> Bool) -> State -> State
forgetFirstPrompts hasStack state =
    Set.filter (\( session, part ) -> part /= "first-prompt" || hasStack session) state


{-| An idle session's last messages, with whether each is open.
-}
lastMessagesOf : (Msg -> msg) -> State -> Session -> LastMessages msg
lastMessagesOf toMsg state session =
    let
        isOpen : String -> Bool
        isOpen part =
            Set.member ( session.session, part ) state
    in
    { lastPrompt = session.lastPrompt
    , promptOpen = isOpen "last-prompt"
    , onTogglePrompt = LastMessageToggled session.session "last-prompt" >> toMsg
    , response = session.lastMessageDoc
    , responseOpen = isOpen "last-response"
    , onToggleResponse = LastMessageToggled session.session "last-response" >> toMsg
    }


{-| The owner's last message and an idle session's last response, each when there
is one, with whether it is open and the message of its fold.
-}
type alias LastMessages msg =
    { lastPrompt : Maybe String
    , promptOpen : Bool
    , onTogglePrompt : Bool -> msg
    , response : RichText.Doc
    , responseOpen : Bool
    , onToggleResponse : Bool -> msg
    }


{-| What stands under the Work line of an idle session: the owner's last message
and the session's last response, folded; an empty node for one there is not.
-}
workIdle : Links msg -> LastMessages msg -> Html msg
workIdle links last =
    div [ class "last-messages" ]
        [ case last.lastPrompt of
            Just prompt ->
                Html.map (fromFoldEvent links last.onTogglePrompt)
                    (lazyPromptEvents last.promptOpen prompt)

            Nothing ->
                text ""
        , Html.map (fromFoldEvent links last.onToggleResponse)
            (lazyResponseEvents last.responseOpen last.response links.prefixes links.project)
        ]


lazyPromptEvents : Bool -> String -> Html FoldEvent
lazyPromptEvents =
    Html.Lazy.lazy2 (\open prompt -> promptEvents open prompt)


{-| The owner's message, as plain text with its line breaks.
-}
promptEvents : Bool -> String -> Html FoldEvent
promptEvents open prompt =
    messageEvents
        { part = "last-prompt"
        , label = Just "You:"
        , openSummary = Nothing
        , open = open
        , doc = RichText.fromText prompt
        , viewLine = List.map plainText
        , whole = span [ class "said" ] [ text prompt ]
        }


lazyResponseEvents : Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
lazyResponseEvents =
    Html.Lazy.lazy4 (\open response prefixes project -> responseEvents open response prefixes project)


responseEvents : Bool -> RichText.Doc -> List String -> String -> Html FoldEvent
responseEvents open response prefixes project =
    let
        links : Links LinkEvent
        links =
            eventLinks prefixes project
    in
    messageEvents
        { part = "last-response"
        , label = Just "Session:"
        , openSummary = Nothing
        , open = open
        , doc = response
        , viewLine = viewInlines links >> List.map (Html.map Followed)
        , whole = Html.map Followed (richText links response)
        }


{-| A message under its label, if it has one; an empty node for an empty doc.
One line of at most 200 characters is shown whole. Any other message is folded
to its first line, cut at that length, or away entirely when it has none. An
open one with an `openSummary` reads that where the label and first line stood.
-}
messageEvents :
    { part : String
    , label : Maybe String
    , openSummary : Maybe String
    , open : Bool
    , doc : RichText.Doc
    , viewLine : List Inline -> List (Html FoldEvent)
    , whole : Html FoldEvent
    }
    -> Html FoldEvent
messageEvents message =
    let
        said : List (Html FoldEvent)
        said =
            message.label
                |> Maybe.map (\label -> [ span [ class "said-by" ] [ text label ], text " " ])
                |> Maybe.withDefault []

        summaryOf : List (Html FoldEvent) -> List (Html FoldEvent)
        summaryOf line =
            case ( message.open, message.openSummary ) of
                ( True, Just words ) ->
                    [ text words ]

                _ ->
                    said ++ line

        folded : List (Html FoldEvent) -> Html FoldEvent
        folded line =
            div [ attribute "data-part" message.part ]
                [ details
                    (on "toggle" (Decode.map Toggled toggledOpen) :: openAttributes message.open)
                    [ summary [] (summaryOf line)
                    , div [ attribute "data-part" "rest" ] [ message.whole ]
                    ]
                ]

        firstLineOf : List Inline -> Html FoldEvent
        firstLineOf line =
            span [ attribute "data-part" "first-line" ] (message.viewLine line)
    in
    case RichText.firstLine message.doc of
        Just ( line, rest ) ->
            case ( RichText.shorten 200 line, rest ) of
                ( Nothing, [] ) ->
                    div [ attribute "data-part" message.part ] (said ++ [ message.whole ])

                ( shortened, _ ) ->
                    folded [ firstLineOf (Maybe.withDefault line shortened) ]

        Nothing ->
            if List.isEmpty message.doc then
                text ""

            else
                folded []

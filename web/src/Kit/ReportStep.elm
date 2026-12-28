module Kit.ReportStep exposing (Step(..), historyLimit, historyWith, name)

{-| How a message shows in a report's list of steps. Each component of the page
says so for its own messages, in its reportStep.
-}


{-| Each with the step's name. An unlisted step adds nothing to the history. A
typing step is a message that carries what a text field now holds, as sent on
each change of it.
-}
type Step
    = Unlisted String
    | Listed String
    | Typing String


name : Step -> String
name step =
    case step of
        Unlisted called ->
            called

        Listed called ->
            called

        Typing called ->
            called


{-| The history, newest first, with the step. A typing step right after one of
the same name adds nothing.
-}
historyWith : Step -> List String -> List String
historyWith step history =
    case step of
        Unlisted _ ->
            history

        Listed called ->
            List.take historyLimit (called :: history)

        Typing called ->
            if List.head history == Just called then
                history

            else
                List.take historyLimit (called :: history)


historyLimit : Int
historyLimit =
    500

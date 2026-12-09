mock_provider "aws" {}
override_data {
  target = data.aws_caller_identity.current
  values = { account_id = "737498657979" }
}
run "registered_consumers_have_isolated_encrypted_queues" {
  command = plan
  assert {
    condition     = length(aws_sqs_queue.consumer) == 76 && length(aws_sqs_queue.consumer_dlq) == 76 && length(aws_sns_topic_subscription.consumer) == 76
    error_message = "Every registered durable consumer needs its own queue, DLQ and exact subject subscription."
  }
  assert {
    condition     = alltrue([for q in aws_sqs_queue.consumer : q.sqs_managed_sse_enabled && q.message_retention_seconds == 86400 && q.visibility_timeout_seconds == 900 && q.receive_wait_time_seconds == 20])
    error_message = "Consumer queues must be encrypted, bounded to 24 hours and use long polling."
  }
  assert {
    condition     = alltrue([for s in aws_sns_topic_subscription.consumer : s.raw_message_delivery && s.filter_policy_scope == "MessageAttributes"])
    error_message = "The existing SQS handler requires raw envelopes and exact subject attributes."
  }
  assert {
    condition     = alltrue([for name, s in aws_sns_topic_subscription.consumer : jsondecode(s.filter_policy).subject == [local.consumers[name].subject]])
    error_message = "A queue must receive only the exact registered consumer subject."
  }
  assert {
    condition     = jsondecode(aws_sns_topic_policy.events.policy).Statement[1].Condition.ArnNotEquals["aws:PrincipalArn"] == "arn:aws:iam::737498657979:role/helivanta-development-outbox-dispatcher"
    error_message = "Other workloads must not inject publication events."
  }
  assert {
    condition     = jsondecode(aws_sns_topic_policy.events.policy).Statement[2].Action == ["sns:Publish", "sns:Subscribe"]
    error_message = "SNS topic policies require supported explicit actions; protect publication and subscription over TLS."
  }
  assert {
    condition     = aws_sns_topic.events.kms_master_key_id == "alias/aws/sns"
    error_message = "Events must be encrypted at rest."
  }
}
run "wrong_account_is_refused" {
  command = plan
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  expect_failures = [data.aws_caller_identity.current]
}

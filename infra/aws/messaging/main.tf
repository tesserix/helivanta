locals {
  inventory = jsondecode(file("${path.module}/../../../docs/api/reference/inventory.json"))
  consumers = { for item in flatten([
    for module in local.inventory.modules : [for consumer in module.consumers : merge(consumer, { owner = module.name })]
  ]) : item.name => item }
  topic_arn     = "arn:aws:sns:ap-south-1:737498657979:helivanta-development-events"
  publisher_arn = "arn:aws:iam::737498657979:role/helivanta-development-outbox-dispatcher"
}

resource "aws_sns_topic" "events" {
  name              = "helivanta-development-events"
  kms_master_key_id = "alias/aws/sns"
  lifecycle { prevent_destroy = true }
}

resource "aws_sns_topic_policy" "events" {
  arn = aws_sns_topic.events.arn
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "PublicationOnlyFromDispatcher", Effect = "Allow", Principal = { AWS = "arn:aws:iam::737498657979:root" },
      Action    = "sns:Publish", Resource = local.topic_arn,
      Condition = { ArnEquals = { "aws:PrincipalArn" = local.publisher_arn } }
      }, {
      Sid       = "RefuseOtherPublishers", Effect = "Deny", Principal = "*",
      Action    = "sns:Publish", Resource = local.topic_arn,
      Condition = { ArnNotEquals = { "aws:PrincipalArn" = local.publisher_arn } }
      }, {
      Sid       = "RequireTLS", Effect = "Deny", Principal = "*", Action = ["sns:Publish", "sns:Subscribe"], Resource = local.topic_arn,
      Condition = { Bool = { "aws:SecureTransport" = "false", "aws:PrincipalIsAWSService" = "false" } }
    }]
  })
}

resource "aws_sqs_queue" "consumer_dlq" {
  for_each                  = local.consumers
  name                      = "helivanta-development-${each.key}-dlq"
  sqs_managed_sse_enabled   = true
  message_retention_seconds = 86400
  max_message_size          = 262144
  receive_wait_time_seconds = 20
  redrive_allow_policy = jsonencode({
    redrivePermission = "byQueue"
    sourceQueueArns   = ["arn:aws:sqs:ap-south-1:737498657979:helivanta-development-${each.key}"]
  })
  tags = { owner = each.value.owner, consumer = each.key }
  lifecycle { prevent_destroy = true }
}

resource "aws_sqs_queue" "consumer" {
  for_each                   = local.consumers
  name                       = "helivanta-development-${each.key}"
  sqs_managed_sse_enabled    = true
  message_retention_seconds  = 86400
  max_message_size           = 262144
  visibility_timeout_seconds = 900
  receive_wait_time_seconds  = 20
  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.consumer_dlq[each.key].arn
    maxReceiveCount     = 5
  })
  tags = { owner = each.value.owner, consumer = each.key }
  lifecycle { prevent_destroy = true }
}

resource "aws_sqs_queue_policy" "consumer" {
  for_each  = local.consumers
  queue_url = aws_sqs_queue.consumer[each.key].url
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "ExactProductTopic", Effect = "Allow", Principal = { Service = "sns.amazonaws.com" },
      Action    = "sqs:SendMessage", Resource = aws_sqs_queue.consumer[each.key].arn,
      Condition = { ArnEquals = { "aws:SourceArn" = local.topic_arn }, StringEquals = { "aws:SourceAccount" = "737498657979" } }
      }, {
      Sid       = "RefuseInjectedMessages", Effect = "Deny", Principal = "*", Action = "sqs:SendMessage", Resource = aws_sqs_queue.consumer[each.key].arn,
      Condition = { ArnNotEquals = { "aws:SourceArn" = local.topic_arn } }
      }, {
      Sid       = "RequireTLS", Effect = "Deny", Principal = "*", Action = "sqs:*", Resource = aws_sqs_queue.consumer[each.key].arn,
      Condition = { Bool = { "aws:SecureTransport" = "false", "aws:PrincipalIsAWSService" = "false" } }
    }]
  })
}

resource "aws_sns_topic_subscription" "consumer" {
  for_each             = local.consumers
  topic_arn            = aws_sns_topic.events.arn
  protocol             = "sqs"
  endpoint             = aws_sqs_queue.consumer[each.key].arn
  raw_message_delivery = true
  filter_policy_scope  = "MessageAttributes"
  filter_policy        = jsonencode({ subject = [each.value.subject] })
  depends_on           = [aws_sqs_queue_policy.consumer]
}

output "event_topic_arn" { value = aws_sns_topic.events.arn }
output "durable_consumer_count" { value = length(local.consumers) }
